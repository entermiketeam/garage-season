package main

import "testing"

// Болты одной детали не должны совпадать — иначе до них не дотянуться.
func TestBoltsDistinct(t *testing.T) {
	for _, d := range Parts {
		bl := d.BoltList()
		for i := range bl {
			for j := i + 1; j < len(bl); j++ {
				if bl[i].P.Sub(bl[j].P).Len() < 0.03 {
					t.Errorf("«%s»: болты %d и %d в одной точке", d.Name, i, j)
				}
			}
		}
	}
}
