package security

import (
	"github.com/heroiclabs/nakama-common/runtime"
)

// RegisterSecurityHooks در حال حاضر خالی است.
// در Nakama v3.44.2، هوک BeforeWalletUpdate وجود ندارد و
// WalletUpdate فقط از کد سرور قابل فراخوانی است.
// امنیت کیف پول از طریق اعتبارسنجی در RPCهای مربوطه تضمین می‌شود.
func RegisterSecurityHooks(initializer runtime.Initializer, logger runtime.Logger) error {
	return nil
}
