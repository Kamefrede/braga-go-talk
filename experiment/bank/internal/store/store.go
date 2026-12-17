// Package store keeps Grumblewick's customers, accounts and transfers in
// memory. It is safe for concurrent use.
package store

import (
	"sync"

	"grumblewick/internal/domain"
)

type Memory struct {
	mu        sync.RWMutex
	customers map[string]domain.Customer
	accounts  map[string]domain.Account
	// accountOrder lists account IDs in the order they were opened.
	accountOrder []string
	transfers    []domain.Transfer
}

func NewMemory() *Memory {
	return &Memory{
		customers: make(map[string]domain.Customer),
		accounts:  make(map[string]domain.Account),
	}
}

func (m *Memory) AddCustomer(c domain.Customer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.customers[c.ID] = c
}

func (m *Memory) AddAccount(a domain.Account) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.accounts[a.ID]; !exists {
		m.accountOrder = append(m.accountOrder, a.ID)
	}
	m.accounts[a.ID] = a
}

func (m *Memory) Customer(id string) (domain.Customer, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	c, ok := m.customers[id]
	if !ok {
		return domain.Customer{}, domain.ErrCustomerNotFound
	}
	return c, nil
}

// Account returns an open account. Closed accounts report
// domain.ErrAccountClosed and hibernating ones a
// *domain.AccountHibernatingError.
func (m *Memory) Account(id string) (domain.Account, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.accounts[id]
	if !ok {
		return domain.Account{}, domain.ErrAccountNotFound
	}
	switch a.Status {
	case domain.StatusClosed:
		return domain.Account{}, domain.ErrAccountClosed
	case domain.StatusHibernating:
		return domain.Account{}, &domain.AccountHibernatingError{
			AccountID: a.ID,
			Since:     a.HibernatingSince,
			WakeUpFee: a.WakeUpFee(),
		}
	}
	return a, nil
}

// AccountsByCustomer returns every account of a customer, whatever its
// status, in the order the accounts were opened.
func (m *Memory) AccountsByCustomer(customerID string) ([]domain.Account, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.customers[customerID]; !ok {
		return nil, domain.ErrCustomerNotFound
	}
	var accounts []domain.Account
	for _, id := range m.accountOrder {
		if a := m.accounts[id]; a.CustomerID == customerID {
			accounts = append(accounts, a)
		}
	}
	return accounts, nil
}

// Balance returns the stored balance of any account, including closed and
// hibernating ones.
func (m *Memory) Balance(accountID string) (domain.Money, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	a, ok := m.accounts[accountID]
	if !ok {
		return domain.Money{}, domain.ErrAccountNotFound
	}
	return a.Balance, nil
}

// ApplyTransfer moves the money and records t. Both accounts must be active
// and hold t's currency. The fee is collected at month end, not here.
func (m *Memory) ApplyTransfer(t domain.Transfer) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if t.FromAccount == t.ToAccount {
		return domain.ErrSameAccount
	}
	if t.Amount.Amount <= 0 {
		return domain.ErrInvalidAmount
	}
	from, ok := m.accounts[t.FromAccount]
	if !ok || from.Status != domain.StatusActive {
		return domain.ErrAccountNotFound
	}
	to, ok := m.accounts[t.ToAccount]
	if !ok || to.Status != domain.StatusActive {
		return domain.ErrAccountNotFound
	}
	if from.Balance.Currency != t.Amount.Currency || to.Balance.Currency != t.Amount.Currency {
		return domain.ErrCurrencyMismatch
	}
	if from.Balance.Amount < t.Amount.Amount {
		return domain.ErrInsufficientFunds
	}

	from.Balance.Amount -= t.Amount.Amount
	to.Balance.Amount += t.Amount.Amount
	m.accounts[from.ID] = from
	m.accounts[to.ID] = to
	m.transfers = append(m.transfers, t)
	return nil
}

// RecentTransfers returns up to limit transfers touching accountID, newest
// first.
func (m *Memory) RecentTransfers(accountID string, limit int) []domain.Transfer {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var recent []domain.Transfer
	for i := len(m.transfers) - 1; i >= 0 && len(recent) < limit; i-- {
		t := m.transfers[i]
		if t.FromAccount == accountID || t.ToAccount == accountID {
			recent = append(recent, t)
		}
	}
	return recent
}
