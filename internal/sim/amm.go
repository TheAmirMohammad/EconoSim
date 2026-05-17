package sim

import (
	"fmt"
	"math/big"
	"sync"
)

// AutomatedMarketMaker implements a constant-product (x * y = k) AMM liquidity pool
// between Gold (soft currency) and Gems (hard currency) with integer math and basis-point fees.
type AutomatedMarketMaker struct {
	mu           sync.RWMutex
	reserveGold  int64
	reserveGems  int64
	feeBasisPts  int64 // e.g., 30 bps = 0.30%
	totalVolume  int64
}

// NewAutomatedMarketMaker initializes an AMM pool with starting liquidity reserves.
func NewAutomatedMarketMaker(initGold, initGems, feeBps int64) *AutomatedMarketMaker {
	if feeBps <= 0 {
		feeBps = 30 // default 0.3%
	}
	return &AutomatedMarketMaker{
		reserveGold: initGold,
		reserveGems: initGems,
		feeBasisPts: feeBps,
	}
}

// SwapGoldForGems swaps input gold for output gems using constant-product formula:
// (x + dx * (1 - fee)) * (y - dy) = x * y
func (amm *AutomatedMarketMaker) SwapGoldForGems(goldIn int64) (gemsOut int64, feeGold int64, err error) {
	if goldIn <= 0 {
		return 0, 0, fmt.Errorf("swap input must be positive")
	}

	amm.mu.Lock()
	defer amm.mu.Unlock()

	feeGold = (goldIn * amm.feeBasisPts) / 10000
	effectiveIn := goldIn - feeGold

	// dy = (y * effectiveIn) / (x + effectiveIn)
	num := new(big.Int).Mul(big.NewInt(amm.reserveGems), big.NewInt(effectiveIn))
	den := new(big.Int).Add(big.NewInt(amm.reserveGold), big.NewInt(effectiveIn))
	dy := new(big.Int).Div(num, den).Int64()

	if dy <= 0 || dy >= amm.reserveGems {
		return 0, 0, fmt.Errorf("insufficient pool liquidity or slippage too high")
	}

	amm.reserveGold += goldIn
	amm.reserveGems -= dy
	amm.totalVolume += goldIn

	return dy, feeGold, nil
}

// SwapGemsForGold swaps gems for gold.
func (amm *AutomatedMarketMaker) SwapGemsForGold(gemsIn int64) (goldOut int64, feeGems int64, err error) {
	if gemsIn <= 0 {
		return 0, 0, fmt.Errorf("swap input must be positive")
	}

	amm.mu.Lock()
	defer amm.mu.Unlock()

	feeGems = (gemsIn * amm.feeBasisPts) / 10000
	effectiveIn := gemsIn - feeGems

	num := new(big.Int).Mul(big.NewInt(amm.reserveGold), big.NewInt(effectiveIn))
	den := new(big.Int).Add(big.NewInt(amm.reserveGems), big.NewInt(effectiveIn))
	dx := new(big.Int).Div(num, den).Int64()

	if dx <= 0 || dx >= amm.reserveGold {
		return 0, 0, fmt.Errorf("insufficient pool liquidity or slippage too high")
	}

	amm.reserveGems += gemsIn
	amm.reserveGold -= dx
	amm.totalVolume += dx

	return dx, feeGems, nil
}

// SpotPriceGoldPerGem returns current spot exchange rate: reserveGold / reserveGems.
func (amm *AutomatedMarketMaker) SpotPriceGoldPerGem() float64 {
	amm.mu.RLock()
	defer amm.mu.RUnlock()
	if amm.reserveGems <= 0 {
		return 0
	}
	return float64(amm.reserveGold) / float64(amm.reserveGems)
}

// Reserves returns current pool liquidity reserves.
func (amm *AutomatedMarketMaker) Reserves() (gold, gems int64) {
	amm.mu.RLock()
	defer amm.mu.RUnlock()
	return amm.reserveGold, amm.reserveGems
}
