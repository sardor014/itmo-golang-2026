package safe_sum

import "math"

// SafeSum последовательно суммирует транзакции, пропуская те, добавление
// которых привело бы к переполнению int64. skipped — индексы пропущенных
// элементов исходного среза, в порядке появления.
func SafeSum(transactions []int64) (total int64, skipped []int) {
	for i, num := range transactions {
		if num > 0 {
			if total > math.MaxInt64-num {
				skipped = append(skipped, i)
				continue
			}
		}

		if num < 0 {
			if total < math.MinInt64-num {
				skipped = append(skipped, i)
				continue
			}
		}

		total += num
	}

	return total, skipped
}
