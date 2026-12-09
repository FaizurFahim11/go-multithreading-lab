// Lab 9 - Multi-threading with Go
// Banking simulation: goroutines, channels, sync.Mutex and sync.WaitGroup.
//
// Run one part at a time (one screenshot per part):
//
//	go run bank.go basic     # Part 1  - plain functions, no concurrency
//	go run bank.go race      # Part 2  - goroutines WITHOUT mutex  -> Screenshot #1
//	go run bank.go mutex     # Part 4  - goroutines WITH mutex     -> Screenshot #2
//	go run bank.go channel   # Part 3  - channel / double-entry    -> Screenshot #3
//	go run bank.go bonus     # Part 5  - deposit() + 3rd transaction, with vs without mutex
//	go run bank.go           # runs everything in order
//
// Race detector:  go run -race bank.go race
package main

import (
	"fmt"
	"os"
	"sync"
	"time"
)

const startingBalance = 2000

// ---------------------------------------------------------------------------
// Account
// ---------------------------------------------------------------------------

type Account struct {
	CustomerID string
	Balance    int
	mu         sync.Mutex
}

// ---------------------------------------------------------------------------
// Part 1 - Basic functions (no concurrency)
// ---------------------------------------------------------------------------

// withdraw reduces the account balance by amount. Not thread-safe.
func withdraw(acct *Account, amount int, source string) {
	if amount > acct.Balance {
		fmt.Printf("  [%s] DECLINED: withdraw %d, balance only %d\n", source, amount, acct.Balance)
		return
	}
	acct.Balance -= amount
	fmt.Printf("  [%s] withdrew %d -> balance %d\n", source, amount, acct.Balance)
}

func runBasic() {
	fmt.Println("=== Part 1: Basic functions (sequential, no goroutines) ===")
	acct := &Account{CustomerID: "C001", Balance: startingBalance}
	fmt.Printf("Starting balance: %d\n", acct.Balance)

	withdraw(acct, 700, "Phone Transfer")
	withdraw(acct, 500, "ATM Withdrawal")

	fmt.Printf("Final balance: %d (expected %d)\n\n", acct.Balance, startingBalance-700-500)
}

// ---------------------------------------------------------------------------
// Part 2 - Goroutines WITHOUT synchronization (race condition)
// ---------------------------------------------------------------------------

// unsafeWithdraw does a read-modify-write with no lock. The short sleep
// stands in for real work (fraud check, network call) between reading the
// balance and writing it back, which makes the lost update easy to see.
func unsafeWithdraw(acct *Account, amount int, source string, wg *sync.WaitGroup) {
	defer wg.Done()

	current := acct.Balance // READ
	fmt.Printf("  [%s] read balance %d\n", source, current)
	time.Sleep(10 * time.Millisecond)

	if amount > current {
		fmt.Printf("  [%s] DECLINED: withdraw %d, balance only %d\n", source, amount, current)
		return
	}
	acct.Balance = current - amount // WRITE (may overwrite another goroutine's write)
	fmt.Printf("  [%s] withdrew %d -> wrote balance %d\n", source, amount, acct.Balance)
}

func unsafeDeposit(acct *Account, amount int, source string, wg *sync.WaitGroup) {
	defer wg.Done()

	current := acct.Balance
	fmt.Printf("  [%s] read balance %d\n", source, current)
	time.Sleep(10 * time.Millisecond)

	acct.Balance = current + amount
	fmt.Printf("  [%s] deposited %d -> wrote balance %d\n", source, amount, acct.Balance)
}

func runRace() {
	fmt.Println("=== Part 2: Goroutines WITHOUT mutex (race condition) ===")
	acct := &Account{CustomerID: "C001", Balance: startingBalance}
	fmt.Printf("Starting balance: %d\n", acct.Balance)

	var wg sync.WaitGroup
	wg.Add(2)
	go unsafeWithdraw(acct, 700, "Phone Transfer", &wg)
	go unsafeWithdraw(acct, 500, "ATM Withdrawal", &wg)
	wg.Wait()

	expected := startingBalance - 700 - 500
	fmt.Printf("Final balance: %d (expected %d)\n", acct.Balance, expected)
	if acct.Balance != expected {
		fmt.Printf("RACE CONDITION: balance is off by %d - one withdrawal was lost!\n\n", acct.Balance-expected)
	} else {
		fmt.Print("(Got lucky this run - try again)\n\n")
	}
}

// ---------------------------------------------------------------------------
// Part 3 - Channels: one processor goroutine owns the ledger (double entry)
// ---------------------------------------------------------------------------

type Transaction struct {
	Amount     int
	Source     string // ATM, Phone, Online, ...
	CustomerID string
}

// transactionProcessor is the ONLY goroutine that touches the balances, so
// no mutex is needed: the channel serializes every update.
func transactionProcessor(txns <-chan Transaction, customerBalance, bankBalance *int, done chan<- bool) {
	for t := range txns {
		if t.Amount > *customerBalance {
			fmt.Printf("  [Processor] DECLINED %-15s customer %s: %d > balance %d\n",
				t.Source, t.CustomerID, t.Amount, *customerBalance)
			continue
		}
		*customerBalance -= t.Amount // debit customer
		*bankBalance += t.Amount     // credit bank (double entry)
		fmt.Printf("  [Processor] CONFIRMED %-15s customer %s: -%d | customer=%d bank=%d\n",
			t.Source, t.CustomerID, t.Amount, *customerBalance, *bankBalance)
	}
	done <- true
}

func runChannel() {
	fmt.Println("=== Part 3: Channels (double-entry transaction processor) ===")
	customerBalance := startingBalance
	bankBalance := 0
	fmt.Printf("Starting: customer=%d bank=%d total=%d\n", customerBalance, bankBalance, customerBalance+bankBalance)

	txns := make(chan Transaction)
	done := make(chan bool)
	go transactionProcessor(txns, &customerBalance, &bankBalance, done)

	// Several goroutines submit requests at the same time.
	requests := []Transaction{
		{Amount: 700, Source: "Phone Transfer", CustomerID: "C001"},
		{Amount: 500, Source: "ATM Withdrawal", CustomerID: "C001"},
		{Amount: 200, Source: "Online Purchase", CustomerID: "C001"},
	}
	var wg sync.WaitGroup
	for _, r := range requests {
		wg.Add(1)
		go func(t Transaction) {
			defer wg.Done()
			fmt.Printf("  [%s] sending request for %d\n", t.Source, t.Amount)
			txns <- t
		}(r)
	}
	wg.Wait()   // all requests sent
	close(txns) // tell the processor there is no more work
	<-done      // wait for the processor to finish

	fmt.Printf("Final: customer=%d bank=%d total=%d (expected customer=%d, total unchanged=%d)\n\n",
		customerBalance, bankBalance, customerBalance+bankBalance, startingBalance-1400, startingBalance)
}

// ---------------------------------------------------------------------------
// Part 4 - Fix the race with sync.Mutex + sync.WaitGroup
// ---------------------------------------------------------------------------

func safeWithdraw(acct *Account, amount int, source string, wg *sync.WaitGroup) {
	defer wg.Done()
	acct.mu.Lock()
	defer acct.mu.Unlock()

	current := acct.Balance
	fmt.Printf("  [%s] read balance %d (lock held)\n", source, current)
	time.Sleep(10 * time.Millisecond) // same delay as the unsafe version

	if amount > current {
		fmt.Printf("  [%s] DECLINED: withdraw %d, balance only %d\n", source, amount, current)
		return
	}
	acct.Balance = current - amount
	fmt.Printf("  [%s] withdrew %d -> balance %d\n", source, amount, acct.Balance)
}

func runMutex() {
	fmt.Println("=== Part 4: Goroutines WITH mutex + WaitGroup ===")
	acct := &Account{CustomerID: "C001", Balance: startingBalance}
	fmt.Printf("Starting balance: %d\n", acct.Balance)

	var wg sync.WaitGroup
	wg.Add(2)
	go safeWithdraw(acct, 700, "Phone Transfer", &wg)
	go safeWithdraw(acct, 500, "ATM Withdrawal", &wg)
	wg.Wait()

	expected := startingBalance - 700 - 500
	fmt.Printf("Final balance: %d (expected %d) -> %s\n\n", acct.Balance, expected, verdict(acct.Balance, expected))
}

// ---------------------------------------------------------------------------
// Part 5 - Bonus: deposit() + third transaction, with vs without mutex
// ---------------------------------------------------------------------------

func deposit(acct *Account, amount int, source string, wg *sync.WaitGroup) {
	defer wg.Done()
	acct.mu.Lock()
	defer acct.mu.Unlock()

	current := acct.Balance
	time.Sleep(10 * time.Millisecond)
	acct.Balance = current + amount
	fmt.Printf("  [%s] deposited %d -> balance %d\n", source, amount, acct.Balance)
}

func runBonus() {
	fmt.Println("=== Part 5 (Bonus): deposit() + 3rd transaction ===")
	// Phone -700, ATM -500, Online Purchase -200, Salary Deposit +1500
	expected := startingBalance - 700 - 500 - 200 + 1500

	fmt.Println("--- WITHOUT mutex ---")
	a := &Account{CustomerID: "C001", Balance: startingBalance}
	var wg sync.WaitGroup
	wg.Add(4)
	go unsafeWithdraw(a, 700, "Phone Transfer", &wg)
	go unsafeWithdraw(a, 500, "ATM Withdrawal", &wg)
	go unsafeWithdraw(a, 200, "Online Purchase", &wg)
	go unsafeDeposit(a, 1500, "Salary Deposit", &wg)
	wg.Wait()
	fmt.Printf("Final balance: %d (expected %d) -> %s\n\n", a.Balance, expected, verdict(a.Balance, expected))

	fmt.Println("--- WITH mutex ---")
	b := &Account{CustomerID: "C001", Balance: startingBalance}
	wg.Add(4)
	go safeWithdraw(b, 700, "Phone Transfer", &wg)
	go safeWithdraw(b, 500, "ATM Withdrawal", &wg)
	go safeWithdraw(b, 200, "Online Purchase", &wg)
	go deposit(b, 1500, "Salary Deposit", &wg)
	wg.Wait()
	fmt.Printf("Final balance: %d (expected %d) -> %s\n\n", b.Balance, expected, verdict(b.Balance, expected))
}

func verdict(got, want int) string {
	if got == want {
		return "CORRECT"
	}
	return "WRONG (race condition)"
}

// ---------------------------------------------------------------------------

func main() {
	mode := "all"
	if len(os.Args) > 1 {
		mode = os.Args[1]
	}

	switch mode {
	case "basic":
		runBasic()
	case "race":
		runRace()
	case "channel":
		runChannel()
	case "mutex":
		runMutex()
	case "bonus":
		runBonus()
	case "all":
		runBasic()
		runRace()
		runChannel()
		runMutex()
		runBonus()
	default:
		fmt.Println("usage: go run bank.go [basic|race|channel|mutex|bonus|all]")
	}
}
