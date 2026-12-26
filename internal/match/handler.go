package match

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand"
	"time"

	"github.com/heroiclabs/nakama-common/runtime"

	"github.com/akftes/nakama_server/internal/config"
	"github.com/akftes/nakama_server/internal/domain/backgammon"
	"github.com/akftes/nakama_server/internal/security"
	"github.com/akftes/nakama_server/internal/transport"
)

const ModuleName = "backgammon"

type matchState struct {
	Presences      map[string]runtime.Presence
	PlayerIDs      []string
	Game           *backgammon.Game
	BetAmount      int64
	Winner         string
	Settled        bool
	RateLimiter    *security.RateLimiter
	MatchID        string
	DisconnectedAt map[string]int64
	TurnStartedAt  int64
	AutoPassStreak map[string]int
	StartedAt      int64
	EndReason      string
	GammonType     int
	MatchCreatedAt int64
}

func (s *matchState) playerOf(userID string) int {
	if len(s.PlayerIDs) > 0 && userID == s.PlayerIDs[0] {
		return backgammon.Player1
	}
	if len(s.PlayerIDs) > 1 && userID == s.PlayerIDs[1] {
		return backgammon.Player2
	}
	return 0
}

func (s *matchState) userIDOf(player int) string {
	if player == backgammon.Player1 && len(s.PlayerIDs) > 0 {
		return s.PlayerIDs[0]
	}
	if player == backgammon.Player2 && len(s.PlayerIDs) > 1 {
		return s.PlayerIDs[1]
	}
	return ""
}

func Register(initializer runtime.Initializer) error {
	return initializer.RegisterMatch(ModuleName, func(
		ctx context.Context,
		logger runtime.Logger,
		db *sql.DB,
		nk runtime.NakamaModule,
	) (runtime.Match, error) {
		return &backgammonMatch{}, nil
	})
}

type backgammonMatch struct{}

func (m *backgammonMatch) MatchInit(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	params map[string]interface{},
) (interface{}, int, string) {
	betAmount := int64(0)
	if v, ok := params["bet_amount"]; ok {
		switch val := v.(type) {
		case float64:
			betAmount = int64(val)
		case int64:
			betAmount = val
		}
	}

	idempotencyKey, _ := params["idempotency"].(string)
	playerA, _ := params["player_a"].(string)
	playerB, _ := params["player_b"].(string)

	playerIDs := []string{}
	if playerA != "" && playerB != "" {
		playerIDs = []string{playerA, playerB}
	}

	state := &matchState{
		Presences:      make(map[string]runtime.Presence),
		PlayerIDs:      playerIDs,
		DisconnectedAt: make(map[string]int64),
		AutoPassStreak: make(map[string]int),
		BetAmount:      betAmount,
		RateLimiter:    security.NewRateLimiter(10, 20),
		GammonType:     1,
		MatchCreatedAt: time.Now().Unix(),
	}

	label := ModuleName
	if idempotencyKey != "" {
		label = fmt.Sprintf("%s idempotency:%s", ModuleName, idempotencyKey)
	}

	return state, config.MatchTickRate, label
}

func (m *backgammonMatch) MatchJoinAttempt(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	tick int64,
	state interface{},
	presence runtime.Presence,
	metadata map[string]string,
) (interface{}, bool, string) {
	s := state.(*matchState)
	userID := presence.GetUserId()

	if len(s.PlayerIDs) > 0 {
		if contains(s.PlayerIDs, userID) {
			return s, true, ""
		}
		return s, false, "not a matched player"
	}

	if s.Game != nil {
		return s, false, "game already started"
	}
	if len(s.Presences) >= 2 {
		return s, false, "match is full"
	}
	return s, true, ""
}

func (m *backgammonMatch) MatchJoin(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	tick int64,
	state interface{},
	presences []runtime.Presence,
) interface{} {
	s := state.(*matchState)
	if mid, ok := ctx.Value(runtime.RUNTIME_CTX_MATCH_ID).(string); ok {
		s.MatchID = mid
	}
	for _, p := range presences {
		userID := p.GetUserId()
		s.Presences[userID] = p
		delete(s.DisconnectedAt, userID)
		if !contains(s.PlayerIDs, userID) {
			s.PlayerIDs = append(s.PlayerIDs, userID)
		}
		logger.Info("Player %s joined match", userID)
	}

	if len(s.Presences) == 2 && s.Game == nil {
		first := backgammon.Player1
		if rand.Intn(2) == 0 {
			first = backgammon.Player2
		}
		s.Game = backgammon.NewGame(first)
		s.TurnStartedAt = time.Now().Unix()
		s.StartedAt = time.Now().Unix()
		s.GammonType = 1

		startData := transport.GameStartData{
			PlayerIDs:   s.PlayerIDs,
			CurrentTurn: s.userIDOf(first),
			Board:       [26]int(s.Game.Board),
			BetAmount:   s.BetAmount,
			CubeValue:   s.Game.CubeValue,
			CubeOwner:   s.userIDOf(s.Game.CubeOwner),
		}
		data, _ := transport.Encode(&transport.ServerMessage{
			Type: "game_start",
			Data: startData,
		})
		dispatcher.BroadcastMessage(config.OpGameStart, data, nil, nil, true)
		logger.Info("Game started. First turn: %s, cube: %d (owner=%d), timer: %ds",
			s.userIDOf(first), s.Game.CubeValue, s.Game.CubeOwner, config.TurnTimerSeconds)
	}

	return s
}

func (m *backgammonMatch) MatchLeave(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	tick int64,
	state interface{},
	presences []runtime.Presence,
) interface{} {
	s := state.(*matchState)

	for _, p := range presences {
		userID := p.GetUserId()
		delete(s.Presences, userID)
		s.RateLimiter.Cleanup(userID)

		if s.Game == nil || s.Game.Winner != 0 || s.Settled {
			logger.Info("Player %s left match (game over)", userID)
			continue
		}

		s.DisconnectedAt[userID] = time.Now().Unix()
		logger.Info("Player %s disconnected (grace %ds)", userID, config.DisconnectGraceSeconds)

		data, _ := transport.Encode(&transport.ServerMessage{
			Type: "player_disconnected",
			Data: map[string]interface{}{
				"user_id":       userID,
				"grace_seconds": config.DisconnectGraceSeconds,
			},
		})
		dispatcher.BroadcastMessage(config.OpPlayerDisconnected, data, nil, nil, true)
	}

	return s
}

func (m *backgammonMatch) MatchLoop(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	tick int64,
	state interface{},
	messages []runtime.MatchData,
) interface{} {
	s := state.(*matchState)

	// Pre-game timeout
	if s.Game == nil && s.BetAmount > 0 && !s.Settled && s.MatchCreatedAt > 0 && len(s.PlayerIDs) >= 2 {
		elapsed := time.Now().Unix() - s.MatchCreatedAt
		if elapsed >= int64(config.PreGameGraceSeconds) {
			logger.Info("Pre-game timeout (%ds): refunding bet=%d, players=%v",
				elapsed, s.BetAmount, s.PlayerIDs)
			m.refundOnPreGameTimeout(ctx, nk, s, logger)

			if len(s.Presences) > 0 {
				data, _ := transport.Encode(&transport.ServerMessage{
					Type: "game_ended",
					Data: transport.GameEndedData{
						Winner:     "",
						Reason:     "pregame_timeout",
						CubeValue:  1,
						GammonType: 1,
					},
				})
				dispatcher.BroadcastMessage(config.OpGameEnded, data, nil, nil, true)
			}
		}
	}

	// Grace period check
	now := time.Now().Unix()
	for userID, ts := range s.DisconnectedAt {
		if now-ts >= config.DisconnectGraceSeconds {
			logger.Info("Grace expired for %s → forfeit", userID)
			m.forfeitOnDisconnect(ctx, nk, dispatcher, s, logger, userID)
			delete(s.DisconnectedAt, userID)
		}
	}

	// Turn timer check
	if s.Game != nil && s.Game.Winner == 0 && s.TurnStartedAt > 0 {
		now = time.Now().Unix()
		timerExpired := now-s.TurnStartedAt >= int64(config.TurnTimerSeconds)

		if s.Game.DoubleOffered != 0 {
			responderPlayer := -s.Game.DoubleOffered
			responderID := s.userIDOf(responderPlayer)
			if responderID != "" && timerExpired {
				if _, connected := s.Presences[responderID]; connected {
					logger.Info("Double response timeout for %s → auto-drop", responderID)
					m.handleDoubleTimeout(ctx, nk, dispatcher, s, logger, responderID)
				}
			}
		} else {
			currentID := s.userIDOf(s.Game.CurrentTurn)
			if currentID != "" && timerExpired {
				if _, connected := s.Presences[currentID]; connected {
					logger.Info("Turn timeout for %s → auto-pass/forfeit", currentID)
					m.handleTurnTimeout(ctx, nk, dispatcher, s, logger, currentID)
				}
			}
		}
	}

	// Retry settlement
	if s.Game != nil && s.Game.Winner != 0 && !s.Settled && s.Winner != "" {
		logger.Info("Retrying settlement (match=%s)", s.MatchID)
		m.settle(ctx, nk, logger, s)
	}

	for _, msg := range messages {
		userID := msg.GetUserId()

		cm, err := transport.DecodeClientMessage(msg.GetData())
		if err != nil {
			logger.Warn("Invalid message from %s: %v", userID, err)
			continue
		}

		_, hasPresence := s.Presences[userID]
		if !hasPresence && cm.Action != transport.ActionForfeit {
			continue
		}
		if !hasPresence {
			logger.Info("Allowing forfeit from disconnected user %s", userID)
		}

		if !s.RateLimiter.Allow(userID) {
			logger.Warn("Rate limit exceeded for user %s", userID)
			continue
		}

		if s.Game == nil || s.Game.Winner != 0 {
			continue
		}

		player := s.playerOf(userID)
		if player == 0 {
			continue
		}

		var sender runtime.Presence
		if p, ok := s.Presences[userID]; ok {
			sender = p
		}

		switch cm.Action {
		case transport.ActionRollDice:
			m.handleRollDice(dispatcher, s, logger, player, userID, sender)
		case transport.ActionMovePiece:
			m.handleMove(ctx, nk, dispatcher, s, logger, player, userID, sender, cm.Data)
		case transport.ActionForfeit:
			m.handleForfeit(ctx, nk, dispatcher, s, logger, player, userID)
		case transport.ActionUndoMove:
			m.handleUndo(dispatcher, s, logger, player, userID, sender)
		case transport.ActionOfferDouble:
			// 🔒 UPDATED: pass ctx, nk for balance checks
			m.handleOfferDouble(ctx, nk, dispatcher, s, logger, player, userID, sender)
		case transport.ActionAcceptDouble:
			m.handleAcceptDouble(ctx, nk, dispatcher, s, logger, player, userID, sender)
		case transport.ActionDropDouble:
			m.handleDropDouble(ctx, nk, dispatcher, s, logger, player, userID, sender)
		case transport.ActionChat:
			m.handleChat(dispatcher, s, logger, userID, sender, cm.Data)
		}
	}

	return s
}

func (m *backgammonMatch) MatchTerminate(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	tick int64,
	state interface{},
	graceSeconds int,
) interface{} {
	s := state.(*matchState)
	logger.Info("Match terminating gracefully (grace=%ds)", graceSeconds)

	if s.BetAmount > 0 && s.Game != nil && s.Game.Winner == 0 && !s.Settled && len(s.PlayerIDs) >= 2 {
		refundKey := "abort:" + s.MatchID
		payload, _ := json.Marshal(map[string]interface{}{
			"reason": "server_shutdown", "bet": s.BetAmount,
		})
		_, _, err := nk.MultiUpdate(
			ctx, nil,
			[]*runtime.StorageWrite{
				{
					Collection: "match_settlements", Key: refundKey,
					UserID: "", Value: string(payload),
					Version: "*", PermissionRead: 0, PermissionWrite: 0,
				},
			},
			nil,
			[]*runtime.WalletUpdate{
				{UserID: s.PlayerIDs[0], Changeset: map[string]int64{"coins": s.BetAmount},
					Metadata: map[string]interface{}{"reason": "backgammon_abort_refund"}},
				{UserID: s.PlayerIDs[1], Changeset: map[string]int64{"coins": s.BetAmount},
					Metadata: map[string]interface{}{"reason": "backgammon_abort_refund"}},
			},
			true,
		)
		if err != nil {
			logger.Error("CRITICAL: abort refund failed: %v", err)
		} else {
			s.Settled = true
		}
	}
	return s
}

func (m *backgammonMatch) MatchSignal(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	tick int64,
	state interface{},
	data string,
) (interface{}, string) {
	return state, ""
}

func (m *backgammonMatch) handleRollDice(
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	player int,
	userID string,
	sender runtime.Presence,
) {
	if player != s.Game.CurrentTurn {
		m.sendError(dispatcher, logger, sender, "not_your_turn", "It's not your turn")
		return
	}
	if s.Game.DoubleOffered != 0 {
		m.sendError(dispatcher, logger, sender, "waiting_double_response", "Waiting for double response")
		return
	}
	dice, err := s.Game.RollDice()
	if err != nil {
		m.sendError(dispatcher, logger, sender, "cannot_roll", err.Error())
		return
	}

	noMoves := !s.Game.HasMovesLeft()
	
	// 🔒 لیست حرکت‌های مجاز (قبل از EndTurn، چون EndTurn تاس را پاک می‌کند)
	var validMoves []transport.MoveDto
	if !noMoves {
		for _, mv := range s.Game.GetValidMoves(player) {
			validMoves = append(validMoves, transport.MoveDto{
				From: mv.From,
				To:   mv.To,
			})
		}
	}
	
	if noMoves {
		s.AutoPassStreak[userID] = 0
		s.Game.EndTurn()
		s.TurnStartedAt = time.Now().Unix()
		logger.Info("Player %s rolled %v but has no valid moves → auto-pass", userID, dice)
	}

	data, _ := transport.Encode(&transport.ServerMessage{
		Type: "dice_rolled",
		Data: transport.DiceRolledData{
			Dice:       dice,
			NextTurn:   s.userIDOf(s.Game.CurrentTurn),
			Roller:     userID,
			NoMoves:    noMoves,
			ValidMoves: validMoves,
		},
	})
	dispatcher.BroadcastMessage(config.OpDiceRolled, data, nil, nil, true)
	logger.Info("Player %s rolled: %v (next_turn=%s, no_moves=%v, valid_moves=%d)",
		userID, dice, s.userIDOf(s.Game.CurrentTurn), noMoves, len(validMoves))
}

func (m *backgammonMatch) handleMove(
	ctx context.Context,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	player int,
	userID string,
	sender runtime.Presence,
	raw json.RawMessage,
) {
	if player != s.Game.CurrentTurn {
		m.sendError(dispatcher, logger, sender, "not_your_turn", "It's not your turn")
		return
	}
	if len(s.Game.Dice) == 0 {
		m.sendError(dispatcher, logger, sender, "no_dice", "Roll dice first")
		return
	}
	var data transport.MovePieceData
	if err := json.Unmarshal(raw, &data); err != nil {
		m.sendError(dispatcher, logger, sender, "invalid_data", "Malformed move")
		return
	}
	result, err := s.Game.ApplyMove(player, data.From, data.To)
	if err != nil {
		m.sendError(dispatcher, logger, sender, "invalid_move", err.Error())
		return
	}

	if s.Game.Winner != 0 {
		s.Winner = userID
		s.EndReason = "backgammon"
		s.GammonType = backgammon.DetectGammonType(s.Game)
		m.broadcastGameEnd(dispatcher, s, logger, "backgammon")
		m.settle(ctx, nk, logger, s)
		return
	}

	if len(s.Game.Dice) == 0 || !s.Game.HasMovesLeft() {
		s.AutoPassStreak[userID] = 0
		s.Game.EndTurn()
		s.TurnStartedAt = time.Now().Unix()
	}

	canUndo := s.Game.CanUndo(player)

	dataOut, _ := transport.Encode(&transport.ServerMessage{
		Type: "move_applied",
		Data: transport.MoveAppliedData{
			From:     data.From,
			To:       data.To,
			DieUsed:  0,
			Board:    [26]int(result.Board),
			NextTurn: s.userIDOf(s.Game.CurrentTurn),
			CanUndo:  canUndo,
		},
	})
	dispatcher.BroadcastMessage(config.OpMoveApplied, dataOut, nil, nil, true)
}

func (m *backgammonMatch) handleUndo(
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	player int,
	userID string,
	sender runtime.Presence,
) {
	if s.Game == nil {
		m.sendError(dispatcher, logger, sender, "no_game", "Game not started")
		return
	}
	if s.Game.Winner != 0 {
		m.sendError(dispatcher, logger, sender, "game_over", "Game is over")
		return
	}
	if s.Game.LastMove == nil || s.Game.LastMove.Player != player {
		m.sendError(dispatcher, logger, sender, "no_move", "You have no move to undo")
		return
	}
	if s.Game.LastMove.Hit || s.Game.LastMove.BorneOff {
		m.sendError(dispatcher, logger, sender, "cannot_undo",
			"Cannot undo a hit or bear-off move")
		return
	}
	if len(s.Game.Dice) == 0 {
		m.sendError(dispatcher, logger, sender, "cannot_undo",
			"Cannot undo: both dice already used")
		return
	}
	if player != s.Game.CurrentTurn {
		m.sendError(dispatcher, logger, sender, "not_your_turn", "It's not your turn")
		return
	}

	entry, err := s.Game.UndoMove(player)
	if err != nil {
		m.sendError(dispatcher, logger, sender, "cannot_undo", err.Error())
		return
	}

	dataOut, _ := transport.Encode(&transport.ServerMessage{
		Type: "move_undone",
		Data: transport.MoveUndoneData{
			From:     entry.From,
			To:       entry.To,
			Board:    [26]int(s.Game.Board),
			Dice:     s.Game.Dice,
			NextTurn: s.userIDOf(s.Game.CurrentTurn),
		},
	})
	dispatcher.BroadcastMessage(config.OpMoveUndone, dataOut, nil, nil, true)
	logger.Info("Player %s undid move %d→%d, dice=%v", userID, entry.From, entry.To, s.Game.Dice)
}

// 🔒 checkBalanceForDouble — بررسی موجودی برای دوبل
// initialCoins = wallet[coins] + betAmount (چون bet در matchmaking کسر شده)
// requiredInitial = bet × newCube × gammon_max
func checkBalanceForDouble(
	ctx context.Context,
	nk runtime.NakamaModule,
	userID string,
	betAmount, requiredInitial int64,
) (int64, error) {
	acct, err := nk.AccountGetId(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("account lookup: %w", err)
	}
	var wallet map[string]int64
	if acct.Wallet != "" {
		_ = json.Unmarshal([]byte(acct.Wallet), &wallet)
	}
	initialCoins := wallet["coins"] + betAmount
	if initialCoins < requiredInitial {
		return initialCoins, fmt.Errorf("insufficient: %d < %d", initialCoins, requiredInitial)
	}
	return initialCoins, nil
}

// 🔒 UPDATED: handleOfferDouble — چک موجودی هر دو بازیکن
func (m *backgammonMatch) handleOfferDouble(
	ctx context.Context,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	player int,
	userID string,
	sender runtime.Presence,
) {
	if s.Game == nil {
		m.sendError(dispatcher, logger, sender, "no_game", "Game not started")
		return
	}
	if s.Game.Winner != 0 {
		m.sendError(dispatcher, logger, sender, "game_over", "Game is over")
		return
	}
	if player != s.Game.CurrentTurn {
		m.sendError(dispatcher, logger, sender, "not_your_turn", "It's not your turn")
		return
	}
	if !s.Game.CanOfferDouble(player) {
		m.sendError(dispatcher, logger, sender, "cannot_double",
			"Cannot offer double: dice already rolled, or cube not owned, or pending offer")
		return
	}

	// 🔒 چک موجودی: هم پیشنهاددهنده، هم حریف باید بتوانند cube جدید را پوشش دهند
	// worst-case = bet × newCube × gammon_max(3)
	if s.BetAmount > 0 {
		newCube := s.Game.CubeValue * 2
		requiredInitial := s.BetAmount * int64(newCube) * config.GammonMaxMultiplier

		// ۱) چک پیشنهاددهنده
		if initial, err := checkBalanceForDouble(ctx, nk, userID, s.BetAmount, requiredInitial); err != nil {
			logger.Warn("Offerer %s insufficient: %v (initial=%d, req=%d)",
				userID, err, initial, requiredInitial)
			m.sendError(dispatcher, logger, sender, "insufficient_balance_for_double",
				"Not enough balance to offer this double")
			return
		}

		// ۲) 🔒 چک حریف (UX: هر دو باید کفایت کنند)
		opponentPlayer := -player
		opponentID := s.userIDOf(opponentPlayer)
		if opponentID != "" {
			if oppInitial, oppErr := checkBalanceForDouble(ctx, nk, opponentID, s.BetAmount, requiredInitial); oppErr != nil {
				logger.Warn("Opponent %s cannot afford double by %s: %v (initial=%d, req=%d)",
					opponentID, userID, oppErr, oppInitial, requiredInitial)
				m.sendError(dispatcher, logger, sender, "opponent_insufficient_balance",
					"Opponent doesn't have enough balance for this double")
				return
			}
		}
	}

	if err := s.Game.OfferDouble(player); err != nil {
		m.sendError(dispatcher, logger, sender, "cannot_double", err.Error())
		return
	}
	s.TurnStartedAt = time.Now().Unix()

	dataOut, _ := transport.Encode(&transport.ServerMessage{
		Type: "double_offered",
		Data: transport.DoubleOfferedData{
			OfferedBy: userID,
			CubeValue: s.Game.CubeValue,
			NewValue:  s.Game.CubeValue * 2,
		},
	})
	dispatcher.BroadcastMessage(config.OpDoubleOffered, dataOut, nil, nil, true)
	logger.Info("Player %s offered double (current=%d, new=%d)",
		userID, s.Game.CubeValue, s.Game.CubeValue*2)
}

// 🔒 UPDATED: handleAcceptDouble — defense-in-depth (offer already validated both)
func (m *backgammonMatch) handleAcceptDouble(
	ctx context.Context,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	player int,
	userID string,
	sender runtime.Presence,
) {
	if s.Game == nil {
		m.sendError(dispatcher, logger, sender, "no_game", "Game not started")
		return
	}
	if s.Game.Winner != 0 {
		m.sendError(dispatcher, logger, sender, "game_over", "Game is over")
		return
	}
	if s.Game.DoubleOffered == 0 {
		m.sendError(dispatcher, logger, sender, "no_double_offered", "No double offer pending")
		return
	}
	if s.Game.DoubleOffered == player {
		m.sendError(dispatcher, logger, sender, "cannot_accept_own", "You can't accept your own double")
		return
	}

	// 🔒 چک موجودی پذیرنده (defense-in-depth)
	if s.BetAmount > 0 {
		newCube := s.Game.CubeValue * 2
		requiredInitial := s.BetAmount * int64(newCube) * config.GammonMaxMultiplier
		if initial, err := checkBalanceForDouble(ctx, nk, userID, s.BetAmount, requiredInitial); err != nil {
			logger.Warn("Accepter %s insufficient: %v (initial=%d, req=%d)",
				userID, err, initial, requiredInitial)
			m.sendError(dispatcher, logger, sender, "insufficient_balance_for_double",
				"Not enough balance to accept this double. You may drop.")
			return
		}
	}

	if err := s.Game.AcceptDouble(player); err != nil {
		m.sendError(dispatcher, logger, sender, "cannot_accept", err.Error())
		return
	}
	s.TurnStartedAt = time.Now().Unix()
	s.AutoPassStreak[userID] = 0

	dataOut, _ := transport.Encode(&transport.ServerMessage{
		Type: "double_accepted",
		Data: transport.DoubleAcceptedData{
			AcceptedBy: userID,
			CubeValue:  s.Game.CubeValue,
			CubeOwner:  s.userIDOf(s.Game.CubeOwner),
			NextTurn:   s.userIDOf(s.Game.CurrentTurn),
		},
	})
	dispatcher.BroadcastMessage(config.OpDoubleAccepted, dataOut, nil, nil, true)
	logger.Info("Player %s accepted double. Cube value=%d, owner=%s",
		userID, s.Game.CubeValue, s.userIDOf(s.Game.CubeOwner))
}

func (m *backgammonMatch) handleDropDouble(
	ctx context.Context,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	player int,
	userID string,
	sender runtime.Presence,
) {
	if s.Game == nil {
		m.sendError(dispatcher, logger, sender, "no_game", "Game not started")
		return
	}
	if s.Game.Winner != 0 {
		m.sendError(dispatcher, logger, sender, "game_over", "Game is over")
		return
	}
	if s.Game.DoubleOffered == 0 {
		m.sendError(dispatcher, logger, sender, "no_double_offered", "No double offer pending")
		return
	}
	if s.Game.DoubleOffered == player {
		m.sendError(dispatcher, logger, sender, "cannot_drop_own", "You can't drop your own double")
		return
	}

	winner, cubeValue, err := s.Game.DropDouble(player)
	if err != nil {
		m.sendError(dispatcher, logger, sender, "cannot_drop", err.Error())
		return
	}

	s.Winner = s.userIDOf(winner)
	s.EndReason = "double_drop"
	s.GammonType = 1

	dataOut, _ := transport.Encode(&transport.ServerMessage{
		Type: "game_ended",
		Data: transport.GameEndedData{
			Winner:     s.Winner,
			Reason:     "double_drop",
			CubeValue:  cubeValue,
			GammonType: 1,
		},
	})
	dispatcher.BroadcastMessage(config.OpGameEnded, dataOut, nil, nil, true)
	logger.Info("Player %s dropped double. Winner: %s, at cube value %d",
		userID, s.Winner, cubeValue)

	m.settle(ctx, nk, logger, s)
}

func (m *backgammonMatch) handleForfeit(
	ctx context.Context,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	player int,
	userID string,
) {
	opponent := backgammon.Player1
	if player == backgammon.Player1 {
		opponent = backgammon.Player2
	}
	s.Winner = s.userIDOf(opponent)
	s.Game.Winner = opponent
	s.EndReason = "forfeit"
	s.GammonType = 1
	m.broadcastGameEnd(dispatcher, s, logger, "forfeit")
	m.settle(ctx, nk, logger, s)
}

func (m *backgammonMatch) handleTurnTimeout(
	ctx context.Context,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	userID string,
) {
	player := s.playerOf(userID)
	if player == 0 {
		return
	}

	s.AutoPassStreak[userID]++
	streak := s.AutoPassStreak[userID]

	if streak >= config.MaxConsecutiveAutoPass {
		opponentPlayer := -player
		s.Winner = s.userIDOf(opponentPlayer)
		s.Game.Winner = opponentPlayer
		s.EndReason = "turn_timeout"
		s.GammonType = 1
		m.broadcastGameEnd(dispatcher, s, logger, "turn_timeout")
		m.settle(ctx, nk, logger, s)
		logger.Info("Player %s hit %d consecutive turn timeouts → auto-forfeit (winner: %s)",
			userID, streak, s.Winner)
		return
	}

	s.Game.EndTurn()
	s.TurnStartedAt = time.Now().Unix()

	logger.Info("Turn timeout for %s → auto-pass (streak=%d/%d)",
		userID, streak, config.MaxConsecutiveAutoPass)

	data, _ := transport.Encode(&transport.ServerMessage{
		Type: "turn_timed_out",
		Data: transport.TurnTimedOutData{
			TimedOutUser:   userID,
			NextTurn:       s.userIDOf(s.Game.CurrentTurn),
			AutoPassStreak: streak,
			MaxAutoPass:    config.MaxConsecutiveAutoPass,
		},
	})
	dispatcher.BroadcastMessage(config.OpTurnTimedOut, data, nil, nil, true)
}

func (m *backgammonMatch) handleDoubleTimeout(
	ctx context.Context,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	responderID string,
) {
	player := s.playerOf(responderID)
	if player == 0 {
		return
	}
	winner, cubeValue, err := s.Game.DropDouble(player)
	if err != nil {
		logger.Warn("Double timeout drop failed: %v", err)
		return
	}
	s.Winner = s.userIDOf(winner)
	s.EndReason = "double_timeout"
	s.GammonType = 1

	dataOut, _ := transport.Encode(&transport.ServerMessage{
		Type: "game_ended",
		Data: transport.GameEndedData{
			Winner:     s.Winner,
			Reason:     "double_timeout",
			CubeValue:  cubeValue,
			GammonType: 1,
		},
	})
	dispatcher.BroadcastMessage(config.OpGameEnded, dataOut, nil, nil, true)
	logger.Info("Double auto-dropped by %s (timeout). Winner: %s, cube: %d",
		responderID, s.Winner, cubeValue)

	m.settle(ctx, nk, logger, s)
}

func (m *backgammonMatch) forfeitOnDisconnect(
	ctx context.Context,
	nk runtime.NakamaModule,
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	disconnectedUserID string,
) {
	if s.Settled || s.Game == nil || s.Game.Winner != 0 {
		return
	}
	disconnectedPlayer := s.playerOf(disconnectedUserID)
	if disconnectedPlayer == 0 {
		return
	}
	var winnerPlayer int
	if disconnectedPlayer == backgammon.Player1 {
		winnerPlayer = backgammon.Player2
	} else {
		winnerPlayer = backgammon.Player1
	}
	s.Winner = s.userIDOf(winnerPlayer)
	s.Game.Winner = winnerPlayer
	s.EndReason = "disconnect"
	s.GammonType = 1
	m.broadcastGameEnd(dispatcher, s, logger, "disconnect")
	m.settle(ctx, nk, logger, s)
}

func (m *backgammonMatch) refundOnPreGameTimeout(
	ctx context.Context,
	nk runtime.NakamaModule,
	s *matchState,
	logger runtime.Logger,
) {
	if s.Settled || s.BetAmount <= 0 || len(s.PlayerIDs) < 2 {
		return
	}
	refundKey := "pregame:" + s.MatchID
	payload, _ := json.Marshal(map[string]interface{}{
		"reason": "pregame_timeout", "bet": s.BetAmount,
	})
	_, _, err := nk.MultiUpdate(
		ctx, nil,
		[]*runtime.StorageWrite{
			{
				Collection: "match_settlements", Key: refundKey,
				UserID: "", Value: string(payload),
				Version: "*", PermissionRead: 0, PermissionWrite: 0,
			},
		},
		nil,
		[]*runtime.WalletUpdate{
			{UserID: s.PlayerIDs[0], Changeset: map[string]int64{"coins": s.BetAmount},
				Metadata: map[string]interface{}{"reason": "backgammon_pregame_refund"}},
			{UserID: s.PlayerIDs[1], Changeset: map[string]int64{"coins": s.BetAmount},
				Metadata: map[string]interface{}{"reason": "backgammon_pregame_refund"}},
		},
		true,
	)
	if err != nil {
		logger.Warn("Pre-game refund failed: %v", err)
		return
	}
	s.Settled = true
	logger.Info("Pre-game refund complete: match=%s, bet=%d, players=%v",
		s.MatchID, s.BetAmount, s.PlayerIDs)
}

func (m *backgammonMatch) broadcastGameEnd(
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	reason string,
) {
	cubeValue := 1
	if s.Game != nil && s.Game.CubeValue > 0 {
		cubeValue = s.Game.CubeValue
	}
	gammonType := s.GammonType
	if gammonType < 1 {
		gammonType = 1
	}
	data, _ := transport.Encode(&transport.ServerMessage{
		Type: "game_ended",
		Data: transport.GameEndedData{
			Winner:     s.Winner,
			Reason:     reason,
			CubeValue:  cubeValue,
			GammonType: gammonType,
		},
	})
	dispatcher.BroadcastMessage(config.OpGameEnded, data, nil, nil, true)
	logger.Info("Game ended. Winner: %s, Reason: %s, Cube: %d, Gammon: %d",
		s.Winner, reason, cubeValue, gammonType)
}

func (m *backgammonMatch) sendError(
	dispatcher runtime.MatchDispatcher,
	logger runtime.Logger,
	sender runtime.Presence,
	code, message string,
) {
	if sender == nil {
		return
	}
	data, _ := transport.Encode(&transport.ServerMessage{
		Type: "error",
		Data: transport.ErrorData{Code: code, Message: message},
	})
	dispatcher.BroadcastMessage(config.OpError, data, []runtime.Presence{sender}, nil, true)
}

func (m *backgammonMatch) handleChat(
	dispatcher runtime.MatchDispatcher,
	s *matchState,
	logger runtime.Logger,
	userID string,
	sender runtime.Presence,
	raw json.RawMessage,
) {
	var data transport.ChatActionData
	if err := json.Unmarshal(raw, &data); err != nil {
		return
	}
	text := data.Text
	if len(text) == 0 || len(text) > 200 {
		return
	}
	senderName := ""
	if sender != nil {
		senderName = sender.GetUsername()
	}
	out, _ := transport.Encode(&transport.ServerMessage{
		Type: "chat_message",
		Data: transport.ChatMessageData{
			SenderID:   userID,
			SenderName: senderName,
			Text:       text,
			Timestamp:  time.Now().Unix(),
		},
	})
	dispatcher.BroadcastMessage(config.OpChatMessage, out, nil, nil, true)
	logger.Info("Chat from %s: %q", userID, text)
}

func (m *backgammonMatch) settle(
	ctx context.Context,
	nk runtime.NakamaModule,
	logger runtime.Logger,
	s *matchState,
) {
	if s.Settled || nk == nil || s.Winner == "" {
		return
	}

	var loserID string
	if len(s.PlayerIDs) >= 2 {
		if s.Winner == s.PlayerIDs[0] {
			loserID = s.PlayerIDs[1]
		} else {
			loserID = s.PlayerIDs[0]
		}
	}

	cubeValue := 1
	if s.Game != nil && s.Game.CubeValue > 0 {
		cubeValue = s.Game.CubeValue
	}

	gammonType := s.GammonType
	if gammonType < 1 {
		gammonType = 1
	}

	reason := s.EndReason
	if reason == "" {
		reason = "unknown"
	}

	effective := s.BetAmount * int64(cubeValue) * int64(gammonType)

	// 🔒 SAFETY NET: اگر بازنده نتواند بپردازد، cap کن
	if loserID != "" && s.BetAmount > 0 && effective > s.BetAmount {
		loserPayment := effective - s.BetAmount
		acct, err := nk.AccountGetId(ctx, loserID)
		if err == nil {
			var w map[string]int64
			if acct.Wallet != "" {
				_ = json.Unmarshal([]byte(acct.Wallet), &w)
			}
			avail := w["coins"]
			if avail < loserPayment {
				logger.Warn("SAFETY NET: capping loser payment for %s: %d → %d",
					loserID, loserPayment, avail)
				effective = s.BetAmount + avail
			}
		}
	}

	endedAt := time.Now().Unix()
	historyWrites := buildHistoryWrites(
		s.MatchID, s.Winner, loserID,
		s.BetAmount, cubeValue, gammonType, reason,
		s.StartedAt, endedAt, effective,
	)

	if err := settleIdempotent(ctx, logger, nk,
		s.MatchID, s.Winner, loserID,
		s.BetAmount, cubeValue, gammonType, reason,
		effective,
		historyWrites,
	); err != nil {
		logger.Warn("Settlement failed (match=%s), will retry: %v", s.MatchID, err)
		return
	}
	s.Settled = true
	logger.Info("Settlement complete: match=%s, winner=%s, effective=%d, cube=%d, gammon=%d",
		s.MatchID, s.Winner, effective, cubeValue, gammonType)

	if s.BetAmount > 0 && s.Winner != "" {
		if _, err := nk.LeaderboardRecordWrite(
			ctx,
			"backgammon_wins",
			s.Winner,
			"",
			1,
			0,
			nil,
			nil,
		); err != nil {
			logger.Warn("Leaderboard wins update failed: %v", err)
		} else {
			logger.Info("Leaderboard updated: user=%s (+1)", s.Winner)
		}
	}
}

func contains(slice []string, item string) bool {
	for _, s := range slice {
		if s == item {
			return true
		}
	}
	return false
}
