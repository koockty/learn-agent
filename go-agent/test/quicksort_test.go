package main

import (
	"fmt"
	"math/rand"
	"sort"
	"testing"
)

// 构造几类"刁钻"输入，专治快排的退化与重复元素问题。
func sortedSlice(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = i
	}
	return s
}

func reversedSlice(n int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = n - i
	}
	return s
}

func equalSlice(n, v int) []int {
	s := make([]int, n)
	for i := range s {
		s[i] = v
	}
	return s
}

func fewUniqueSlice(n, k int, seed int64) []int {
	r := rand.New(rand.NewSource(seed))
	s := make([]int, n)
	for i := range s {
		s[i] = r.Intn(k)
	}
	return s
}

func randomSlice(n int, seed int64) []int {
	r := rand.New(rand.NewSource(seed))
	s := make([]int, n)
	for i := range s {
		s[i] = r.Intn(10 * n) - 5*n
	}
	return s
}

func TestSortsTrickyInputs(t *testing.T) {
	const n = 500
	cases := map[string][]int{
		"已有序":   sortedSlice(n),
		"完全逆序":  reversedSlice(n),
		"全部相等":  equalSlice(n, 42),
		"少量不同值": fewUniqueSlice(n, 3, 7),
		"大量重复":  fewUniqueSlice(n, n/20, 8),
		"随机":    randomSlice(n, 9),
	}

	for name, src := range cases {
		want := append([]int(nil), src...)
		sort.Ints(want)

		for _, s := range allSorts {
			t.Run(fmt.Sprintf("%s/%s", s.name, name), func(t *testing.T) {
				got := append([]int(nil), src...)
				s.fn(got)

				if len(got) != len(want) {
					t.Fatalf("长度不一致 got=%d want=%d", len(got), len(want))
				}
				for i := range want {
					if got[i] != want[i] {
						t.Fatalf("下标 %d 处结果错误: got=%d want=%d", i, got[i], want[i])
					}
				}
				if !sort.IntsAreSorted(got) {
					t.Fatalf("结果未有序")
				}
			})
		}
	}
}

// TestQuickSortPivotOnSorted 检查三数取中确实避开了"有序输入退化"：
// 100000 个已有序元素应在极短时间内排完（若退化成 O(n^2) 会明显超时）。
func TestQuickSortPivotOnSorted(t *testing.T) {
	src := reversedSlice(100000)
	QuickSort(src)
	if !sort.IntsAreSorted(src) {
		t.Fatalf("逆序大数组排序失败")
	}
}

func BenchmarkSortsSmall(b *testing.B) {
	src := randomSlice(100, 1)
	for _, s := range allSorts {
		b.Run(s.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				tmp := append([]int(nil), src...)
				s.fn(tmp)
			}
		})
	}
}

// BenchmarkSortsLarge 只在较大规模上比较较快的那几个算法
// （冒泡 O(n^2) 在这个规模下太慢，不参与）。
func BenchmarkSortsLarge(b *testing.B) {
	fast := []sortFunc{
		{"希尔排序(Knuth)", ShellSort},
		{"希尔排序(n/2)", ShellSortHalf},
		{"快速排序(Hoare+三数取中)", QuickSort},
		{"快速排序(Lomuto)", QuickSortLomuto},
		{"快速排序(三路划分)", QuickSortThreeWay},
	}
	src := randomSlice(100000, 2)
	for _, s := range fast {
		b.Run(s.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				tmp := append([]int(nil), src...)
				s.fn(tmp)
			}
		})
	}
}
