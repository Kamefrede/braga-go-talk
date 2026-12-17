package main

import (
	"log/slog"
	"os"
	"strconv"
)

func sum(values []int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}

func largest(values []int) (int, bool) {
	if len(values) == 0 {
		return 0, false
	}
	largest := values[0]
	for _, v := range values[1:] {
		if v > largest {
			largest = v
		}
	}
	return largest, true
}

func main() {
	var values []int
	for _, arg := range os.Args[1:] {
		n, err := strconv.Atoi(arg)
		if err != nil {
			slog.Error("not a number", "arg", arg)
			os.Exit(1)
		}
		values = append(values, n)
	}
	slog.Info("sum", "value", sum(values))
	if value, ok := largest(values); ok {
		slog.Info("largest", "value", value)
	}
}
