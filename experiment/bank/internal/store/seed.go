package store

import (
	"time"

	"grumblewick/internal/domain"
)

func date(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// Seeded returns a store with the demo customers and accounts.
func Seeded() *Memory {
	m := NewMemory()

	m.AddCustomer(domain.Customer{ID: "cus-001", Name: "Mildred Puddle", Since: date(2019, time.April, 2)})
	m.AddCustomer(domain.Customer{ID: "cus-002", Name: "Bartholomew Crumb", Since: date(2021, time.October, 17)})
	m.AddCustomer(domain.Customer{ID: "cus-003", Name: "Ottoline Fenn", Since: date(2023, time.January, 9)})

	m.AddAccount(domain.Account{
		ID: "acc-1001", CustomerID: "cus-001", Nickname: "Rainy day jar",
		Balance: domain.Money{Amount: 1_250_00, Currency: domain.EUR},
		Status:  domain.StatusActive, OpenedAt: date(2019, time.April, 2),
	})
	m.AddAccount(domain.Account{
		ID: "acc-1002", CustomerID: "cus-001", Nickname: "Holiday tin",
		Balance: domain.Money{Amount: 430_75, Currency: domain.GBP},
		Status:  domain.StatusActive, OpenedAt: date(2020, time.June, 21),
	})
	m.AddAccount(domain.Account{
		ID: "acc-1003", CustomerID: "cus-001", Nickname: "Biscuit fund",
		Balance: domain.Money{Amount: 89_10, Currency: domain.EUR},
		Status:  domain.StatusActive, OpenedAt: date(2022, time.March, 14),
	})
	m.AddAccount(domain.Account{
		ID: "acc-1004", CustomerID: "cus-002", Nickname: "Main",
		Balance: domain.Money{Amount: 3_020_00, Currency: domain.USD},
		Status:  domain.StatusActive, OpenedAt: date(2021, time.October, 17),
	})
	m.AddAccount(domain.Account{
		ID: "acc-1005", CustomerID: "cus-002", Nickname: "Old savings",
		Balance: domain.Money{Amount: 12_00, Currency: domain.EUR},
		Status:  domain.StatusHibernating, OpenedAt: date(2021, time.October, 17),
		HibernatingSince: date(2025, time.March, 2),
	})
	m.AddAccount(domain.Account{
		ID: "acc-1006", CustomerID: "cus-003", Nickname: "Ski trip",
		Balance: domain.Money{Amount: 0, Currency: domain.CHF},
		Status:  domain.StatusClosed, OpenedAt: date(2023, time.January, 9),
	})
	m.AddAccount(domain.Account{
		ID: "acc-1007", CustomerID: "cus-001", Nickname: "Conference fund",
		Balance: domain.Money{Amount: 640_00, Currency: domain.USD},
		Status:  domain.StatusActive, OpenedAt: date(2024, time.September, 30),
	})
	m.AddAccount(domain.Account{
		ID: "acc-1008", CustomerID: "cus-003", Nickname: "Everyday",
		Balance: domain.Money{Amount: 2_310_45, Currency: domain.EUR},
		Status:  domain.StatusActive, OpenedAt: date(2024, time.February, 1),
	})

	return m
}
