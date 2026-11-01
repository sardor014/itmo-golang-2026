package main

import (
	"fmt"
)

func PrintOrderCategory(amount int) {
	if amount < 0 {
		return
	}

	var category string
	switch {
	case amount < 10000:
		category = "small"
	case amount < 50000:
		category = "regular"
	default:
		category = "large"
	}

	fmt.Printf("Сумма заказа: %d коп.\n", amount)
	fmt.Printf("Категория: %s\n", category)
}

func main() {
	arr := []int{7500, 25000, 0, -1}

	for _, amount := range arr {
		PrintOrderCategory(amount)
	}
}
