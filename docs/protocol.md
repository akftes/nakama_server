### `dice_rolled` (OpCode = 3)

پس از ریختن تاس توسط بازیکن نوبت‌دار، این پیام به هر دو بازیکن broadcast می‌شود.

```json
{
  "type": "dice_rolled",
  "data": {
    "dice": [3, 5],
    "next_turn": "user-id-of-current-player",
    "roller": "user-id-of-roller",
    "no_moves": false,
    "valid_moves": [
      {"from": 0, "to": 3},
      {"from": 0, "to": 5},
      {"from": 11, "to": 8},
      {"from": 16, "to": 13}
    ]
  }
}
