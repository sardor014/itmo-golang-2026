package main

import "fmt"

func AnalyzeOrders(orders []int) (min_sum int, max_sum int, total_sum int, average_sum float64) {
	if len(orders) == 0 {
		return 0, 0, 0, 0
	}

	min_sum = orders[0]
	max_sum = orders[0]
	for _, order := range orders {
		if order < min_sum {
			min_sum = order
		}
		if order > max_sum {
			max_sum = order
		}

		total_sum += order
	}

	average_sum = float64(total_sum) / float64(len(orders))

	return min_sum, max_sum, total_sum, average_sum
}

func main() {
	arr := []int{2, 3, 4}
	fmt.Println(AnalyzeOrders(arr))
}
