package wallet_test

import (
	"testing"

	"lunyu/internal/domain/wallet"
)

func TestCanAfford(t *testing.T) {
	cases := []struct {
		name    string
		balance int64
		want    bool
	}{
		{name: "刚好够一条", balance: 40, want: true},
		{name: "够多条", balance: 9_960, want: true},
		{name: "差一鱼元", balance: 39, want: false},
		{name: "余额为零", balance: 0, want: false},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := wallet.CanAfford(testCase.balance); got != testCase.want {
				t.Fatalf("CanAfford(%d) = %v, want %v", testCase.balance, got, testCase.want)
			}
		})
	}
}

func TestChargeEntry(t *testing.T) {
	entry := wallet.ChargeEntry("entry-1", "acc-1", "round-1", "message-1")

	if entry.ID != "entry-1" {
		t.Fatalf("ID = %q", entry.ID)
	}
	if entry.AccountID != "acc-1" {
		t.Fatalf("AccountID = %q", entry.AccountID)
	}
	if entry.Kind != wallet.KindCharge {
		t.Fatalf("Kind = %q, want %q", entry.Kind, wallet.KindCharge)
	}
	if entry.AmountFish != -40 {
		t.Fatalf("AmountFish = %d, want -40", entry.AmountFish)
	}
	if entry.RefType != wallet.RefRound {
		t.Fatalf("RefType = %q, want %q", entry.RefType, wallet.RefRound)
	}
	if entry.RefID != "round-1" {
		t.Fatalf("RefID = %q", entry.RefID)
	}
	if entry.IdempotencyKey != "message-1" {
		t.Fatalf("IdempotencyKey = %q, want the answer message id", entry.IdempotencyKey)
	}
}

func TestChargeKeyFollowsAnswerMessage(t *testing.T) {
	if got := wallet.ChargeKey("message-1"); got != "message-1" {
		t.Fatalf("ChargeKey = %q, want the answer message id", got)
	}
	if wallet.ChargeKey("message-1") == wallet.ChargeKey("message-2") {
		t.Fatal("different answers must not share a charge key")
	}
}
