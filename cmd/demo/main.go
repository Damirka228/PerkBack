package main

import (
	"context"
	"fmt"
	"log"
	"time"

	benefitv1 "github.com/Damirka228/PerkBack/gen/go/benefit/v1"
	userv1 "github.com/Damirka228/PerkBack/gen/go/user/v1"
	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

const (
	benefitAddr = "127.0.0.1:9090"
	userAddr    = "127.0.0.1:9094"
	category    = "groceries"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := run(ctx); err != nil {
		log.Fatalf("demo failed: %v (requires the running local stack and applied migrations)", err)
	}
}

func run(ctx context.Context) error {
	benefitConn, err := grpc.NewClient(benefitAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("create benefit client: %w", err)
	}
	defer benefitConn.Close()
	userConn, err := grpc.NewClient(userAddr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return fmt.Errorf("create user client: %w", err)
	}
	defer userConn.Close()

	benefit := benefitv1.NewBenefitServiceClient(benefitConn)
	users := userv1.NewUserServiceClient(userConn)
	id := "demo-" + uuid.NewString()
	limitRequest := &benefitv1.GetMonthlyLimitRequest{UserId: id}

	limit, err := benefit.GetMonthlyLimit(ctx, limitRequest)
	if err != nil {
		return fmt.Errorf("read initial monthly limit: %w", err)
	}
	if limit.GetLimitKopecks() != 100_000 || limit.GetAvailableKopecks() != 100_000 {
		return fmt.Errorf("expected a fresh 100000-kopeck monthly limit, got %v", limit)
	}
	fmt.Printf("Demo user: %s\n", id)

	if _, err := users.SetSelectedCategories(ctx, &userv1.SetSelectedCategoriesRequest{
		UserId: id, SelectedCategoryIds: []string{category},
	}); err != nil {
		return fmt.Errorf("select cashback category: %w", err)
	}

	reserve := func(orderID string, purchase int64) (int64, error) {
		resp, err := benefit.ReserveCashback(ctx, &benefitv1.ReserveCashbackRequest{
			OrderId: orderID, UserId: id, ShopId: id + "-shop",
			CategoryId: category, PurchaseAmountKopecks: purchase,
		})
		if err != nil {
			return 0, fmt.Errorf("reserve %s: %w", orderID, err)
		}
		return resp.GetReservedCashbackKopecks(), nil
	}

	// 5% of 1,880,000 kopecks uses 94,000 of the 100,000 limit.
	seedOrder := id + "-seed"
	seed, err := reserve(seedOrder, 1_880_000)
	if err != nil {
		return err
	}
	limit, err = benefit.GetMonthlyLimit(ctx, limitRequest)
	if err != nil {
		return fmt.Errorf("read limit after setup: %w", err)
	}
	if seed != 94_000 || limit.GetAvailableKopecks() != 6_000 {
		return fmt.Errorf("setup: reserved %d, available %d; want 94000 and 6000 (check the 5%% category rate)",
			seed, limit.GetAvailableKopecks())
	}
	fmt.Println("60.00 RUB available. Sending two concurrent requests for 50.00 RUB each.")

	first, second := id+"-a", id+"-b"
	start := make(chan struct{})
	type result struct {
		orderID string
		amount  int64
		err     error
	}
	results := make(chan result, 2)
	for _, orderID := range []string{first, second} {
		go func() {
			<-start
			amount, err := reserve(orderID, 100_000)
			results <- result{orderID, amount, err}
		}()
	}
	close(start)

	amounts := map[string]int64{seedOrder: seed}
	for range 2 {
		res := <-results
		if res.err != nil {
			return res.err
		}
		amounts[res.orderID] = res.amount
		fmt.Printf("  %s: reserved %s\n", res.orderID, rubles(res.amount))
	}
	a, b := amounts[first], amounts[second]
	if min(a, b) != 1_000 || max(a, b) != 5_000 {
		return fmt.Errorf("parallel reservations = %d and %d, want 1000 and 5000 in either order", a, b)
	}

	replayed, err := reserve(first, 100_000)
	if err != nil {
		return err
	}
	if replayed != a {
		return fmt.Errorf("replayed reservation = %d, want %d", replayed, a)
	}
	fmt.Printf("Replay: %s returned the same %s.\n", first, rubles(replayed))

	limit, err = benefit.GetMonthlyLimit(ctx, limitRequest)
	if err != nil {
		return fmt.Errorf("read final monthly limit: %w", err)
	}
	if limit.GetReservedKopecks() != 100_000 || limit.GetCreditedKopecks() != 0 || limit.GetAvailableKopecks() != 0 {
		return fmt.Errorf("unexpected final monthly limit: %v", limit)
	}
	fmt.Printf("Final monthly limit: %s reserved, %s available.\n", rubles(limit.GetReservedKopecks()), rubles(limit.GetAvailableKopecks()))

	history, err := benefit.ListCashbackReservations(ctx, &benefitv1.ListCashbackReservationsRequest{UserId: id})
	if err != nil {
		return fmt.Errorf("read cashback history: %w", err)
	}
	if len(history.GetReservations()) != len(amounts) || history.GetNextPageToken() != "" {
		return fmt.Errorf("expected exactly three reservations in history, got %v", history)
	}
	fmt.Println("History (newest first):")
	for _, entry := range history.GetReservations() {
		amount, found := amounts[entry.GetOrderId()]
		if !found || entry.GetAmountKopecks() != amount || entry.GetStatus() != "reserved" {
			return fmt.Errorf("unexpected history entry: %v", entry)
		}
		delete(amounts, entry.GetOrderId())
		fmt.Printf("  %s: %s (%s)\n", entry.GetOrderId(), rubles(amount), entry.GetStatus())
	}
	fmt.Println("Demo passed. Only records with this run's unique demo ID were created.")
	return nil
}

func rubles(kopecks int64) string {
	return fmt.Sprintf("%d.%02d RUB", kopecks/100, kopecks%100)
}
