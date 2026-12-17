package store

import (
	"errors"
	"testing"

	"grumblewick/internal/domain"
)

func TestAccount(t *testing.T) {
	m := Seeded()

	if a, err := m.Account("acc-1001"); err != nil || a.Nickname != "Rainy day jar" {
		t.Fatalf("Account(acc-1001) = %+v, %v", a, err)
	}
	if _, err := m.Account("acc-9999"); !errors.Is(err, domain.ErrAccountNotFound) {
		t.Errorf("Account(acc-9999) error = %v, want ErrAccountNotFound", err)
	}
	if _, err := m.Account("acc-1006"); !errors.Is(err, domain.ErrAccountClosed) {
		t.Errorf("Account(acc-1006) error = %v, want ErrAccountClosed", err)
	}
	if _, err := m.Account("acc-1005"); err == nil {
		t.Error("Account(acc-1005) succeeded for a hibernating account")
	}
}

func TestAccountsByCustomer(t *testing.T) {
	m := Seeded()

	accounts, err := m.AccountsByCustomer("cus-001")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"acc-1001", "acc-1002", "acc-1003", "acc-1007"}
	if len(accounts) != len(want) {
		t.Fatalf("got %d accounts, want %d", len(accounts), len(want))
	}
	for i, a := range accounts {
		if a.ID != want[i] {
			t.Errorf("accounts[%d] = %s, want %s", i, a.ID, want[i])
		}
	}

	if _, err := m.AccountsByCustomer("cus-404"); !errors.Is(err, domain.ErrCustomerNotFound) {
		t.Errorf("unknown customer error = %v, want ErrCustomerNotFound", err)
	}
}

func TestApplyTransfer(t *testing.T) {
	m := Seeded()
	transfer := domain.Transfer{
		ID:          "c2b7a0f4-5d0e-4f6b-9a51-3f3e8f1c2d77",
		FromAccount: "acc-1001",
		ToAccount:   "acc-1003",
		Amount:      domain.Money{Amount: 50_00, Currency: domain.EUR},
	}
	if err := m.ApplyTransfer(transfer); err != nil {
		t.Fatal(err)
	}

	from, _ := m.Balance("acc-1001")
	to, _ := m.Balance("acc-1003")
	if from.Amount != 1_200_00 || to.Amount != 139_10 {
		t.Errorf("balances after transfer = %v, %v", from, to)
	}
	if recent := m.RecentTransfers("acc-1003", 10); len(recent) != 1 || recent[0].ID != transfer.ID {
		t.Errorf("RecentTransfers = %+v", recent)
	}
}

func TestApplyTransferRejects(t *testing.T) {
	tests := []struct {
		name   string
		from   string
		to     string
		amount domain.Money
		want   error
	}{
		{"same account", "acc-1001", "acc-1001", domain.Money{Amount: 1, Currency: domain.EUR}, domain.ErrSameAccount},
		{"zero amount", "acc-1001", "acc-1003", domain.Money{Currency: domain.EUR}, domain.ErrInvalidAmount},
		{"unknown account", "acc-1001", "acc-9999", domain.Money{Amount: 1, Currency: domain.EUR}, domain.ErrAccountNotFound},
		{"hibernating account", "acc-1001", "acc-1005", domain.Money{Amount: 1, Currency: domain.EUR}, domain.ErrAccountNotFound},
		{"wrong currency", "acc-1001", "acc-1002", domain.Money{Amount: 1, Currency: domain.EUR}, domain.ErrCurrencyMismatch},
		{"not enough money", "acc-1003", "acc-1001", domain.Money{Amount: 1_000_00, Currency: domain.EUR}, domain.ErrInsufficientFunds},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := Seeded()
			err := m.ApplyTransfer(domain.Transfer{FromAccount: tt.from, ToAccount: tt.to, Amount: tt.amount})
			if !errors.Is(err, tt.want) {
				t.Errorf("ApplyTransfer error = %v, want %v", err, tt.want)
			}
		})
	}
}
