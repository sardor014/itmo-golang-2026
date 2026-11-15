package analytics

type Sale struct {
	Product          string
	Category         string
	Quantity         int
	UnitPriceKopecks int64
	Cancelled        bool
}

type Report struct {
	RevenueKopecks    int64
	UnitsSold         int
	RevenueByCategory map[string]int64
	TopProduct        string
	InvalidSales      int
}

func AnalyzeSales(sales []Sale) Report {
	var totalRevenue int64
	unitsSold := 0
	invalidSales := 0

	revenueByCategory := make(map[string]int64)
	unitsByProduct := make(map[string]int)

	for _, sale := range sales {
		if sale.Cancelled {
			continue
		}

		if sale.Product == "" || sale.Category == "" || sale.Quantity <= 0 || sale.UnitPriceKopecks <= 0 {
			invalidSales++
			continue
		}

		saleRevenue := int64(sale.Quantity) * sale.UnitPriceKopecks

		totalRevenue += saleRevenue
		unitsSold += sale.Quantity
		revenueByCategory[sale.Category] += saleRevenue
		unitsByProduct[sale.Product] += sale.Quantity
	}

	return Report{
		RevenueKopecks:    totalRevenue,
		UnitsSold:         unitsSold,
		RevenueByCategory: revenueByCategory,
		TopProduct:        getTopProduct(unitsByProduct),
		InvalidSales:      invalidSales,
	}
}

func getTopProduct(unitsByProduct map[string]int) string {
	topProduct := ""
	topUnitsSold := 0

	for product, units := range unitsByProduct {
		if units > topUnitsSold || (units == topUnitsSold && product < topProduct) {
			topUnitsSold = units
			topProduct = product
		}
	}

	return topProduct
}
