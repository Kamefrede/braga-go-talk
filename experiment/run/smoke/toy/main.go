package main

import (
	"fmt"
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

func main() {
	var values []int
	for _, arg := range os.Args[1:] {
		n, err := strconv.Atoi(arg)
		if err != nil {
			fmt.Println("not a number:", arg)
			os.Exit(1)
		}
		values = append(values, n)
	}
	fmt.Println("sum:", sum(values))
}
