# Lab 9 – Multi-threading with Go

A banking simulation that shows how goroutines can corrupt a shared balance, and how to fix that with `sync.Mutex`, `sync.WaitGroup`, and channels.

## How to run

```bash
go version                 # verify Go is installed
go run bank.go basic       # Part 1 – plain functions, no concurrency
go run bank.go race        # Part 2 – goroutines WITHOUT mutex (Screenshot #1)
go run bank.go channel     # Part 3 – channel / double-entry processor (Screenshot #3)
go run bank.go mutex       # Part 4 – goroutines WITH mutex + WaitGroup (Screenshot #2)
go run bank.go bonus       # Part 5 – deposit() + Online Purchase, with vs without mutex
go run -race bank.go race  # Go race detector reports "WARNING: DATA RACE"
go run bank.go             # run every part in order
```

Starting balance is 2000. Phone Transfer withdraws 700 and ATM Withdrawal withdraws 500, so the correct final balance is **800**.

## Screenshots

### Screenshot #1 – Race condition (incorrect balance)
`go run bank.go race`: final balance is 1300 or 1500 instead of 800.

![Race condition](screenshots/screenshot1_race.png)

### Screenshot #2 – Goroutines with mutex (correct balance)
`go run bank.go mutex`: final balance is 800.

![Mutex](screenshots/screenshot2_mutex.png)

### Screenshot #3 – Channel results
`go run bank.go channel`: the processor confirms each transaction, and customer + bank always totals 2000.

![Channel](screenshots/screenshot3_channel.png)

### Bonus – deposit() + third transaction, without vs with mutex
`go run bank.go bonus`: the balance is wrong without the mutex and 2100 with it.

![Bonus](screenshots/screenshot4_bonus.png)

### Bonus – Go race detector
`go run -race bank.go race`

![Race detector](screenshots/screenshot5_race_detector.png)

### Part 1 – Basic sequential functions
`go run bank.go basic`

![Basic](screenshots/screenshot0_basic.png)

## Observations

**Without a mutex:** both goroutines read the balance (2000) before either writes it back. Each then writes its own result (1300 or 1500), and the later write overwrites the earlier one. One withdrawal is lost: a "lost update." The final balance changes from run to run depending on which goroutine finishes last, and `go run -race` flags the access as a data race. In the bonus run with four transactions, even the salary deposit can disappear.

**With a mutex:** only one goroutine can be inside the read-modify-write at a time. The second goroutine waits for the lock and then reads the already-updated balance. The order of transactions may change between runs, but the final balance is always 800 (2100 in the bonus run). The race detector reports nothing. `sync.WaitGroup` makes `main` wait for all goroutines to finish before printing the result; without it, the program could exit before the transactions run.

**With channels:** goroutines never touch the balances directly. They send a `Transaction{Amount, Source, CustomerID}` to a channel, and one processor goroutine applies each one as a double entry (`customerBalance -= amount`, `bankBalance += amount`). Since only one goroutine owns the ledger, no lock is needed, and customer + bank always adds up to the starting 2000. This is how real banking systems centralize ledger updates.

*Note:* `time.Sleep` between reading and writing the balance simulates real processing time (for example, a fraud check). It widens the race window so the bug shows up on every run instead of only occasionally.
