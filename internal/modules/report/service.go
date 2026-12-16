package report

import (
	"context"
	"log"
	"time"
)

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

// SalesReport covers orders placed from the start of `from` up to the start
// of `to` (exclusive). fromDay and toDay are the inclusive dates echoed back.
func (s *Service) SalesReport(ctx context.Context, from, to time.Time, fromDay, toDay string, topN int, lowStockThreshold int64) (*SalesReport, error) {
	totals, err := s.repo.Totals(ctx, from, to)
	if err != nil {
		log.Printf("sales report: totals: %v", err)
		return nil, err
	}
	if totals.PaidOrders > 0 {
		totals.AverageOrderValue = totals.Revenue / totals.PaidOrders
	}

	daily, err := s.repo.Daily(ctx, from, to)
	if err != nil {
		log.Printf("sales report: daily: %v", err)
		return nil, err
	}

	top, err := s.repo.TopProducts(ctx, from, to, topN)
	if err != nil {
		log.Printf("sales report: top products: %v", err)
		return nil, err
	}

	lowStock, err := s.repo.LowStock(ctx, lowStockThreshold)
	if err != nil {
		log.Printf("sales report: low stock: %v", err)
		return nil, err
	}

	fulfilment, err := s.repo.FulfilmentCounts(ctx)
	if err != nil {
		log.Printf("sales report: fulfilment: %v", err)
		return nil, err
	}

	return &SalesReport{
		From:        fromDay,
		To:          toDay,
		Totals:      totals,
		Daily:       daily,
		TopProducts: top,
		LowStock:    lowStock,
		Fulfilment:  fulfilment,
	}, nil
}
