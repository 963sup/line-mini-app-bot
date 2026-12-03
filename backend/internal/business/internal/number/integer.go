// Package number defines numeric limits shared by browser-facing business contracts.
package number

// MaxSafeInteger is the largest integer represented exactly by JavaScript numbers.
const MaxSafeInteger int64 = 1<<53 - 1
