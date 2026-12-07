package main

import (
	"math/rand"
	"sort"
	"testing"
)

func TestSortsAgainstStdlib(t *testing.T) {
	cases := [][]int{
		{},
		{1},
		{2, 1},
		{1, 2},
		{5, 2, 9, 1, 5, 6},
		{1, 2, 3, 4, 5},
		{5, 4, 3, 2, 1},
		{-3, 0, -100, 42, 7},
		{0, 0, 0},
		{1000000, -1000000, 0},
		{7, 7, 7, 7, 1, 7},
		// 超过快排的插入排序阈值(12)，覆盖大区间递归分支
		{13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0},
		{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19},
	}

	for _, s := range allSorts {
		for _, c := range cases {
			got := append([]int(nil), c...)
			want := append([]int(nil), c...)
			sort.Ints(want)

			s.fn(got)
			if len(got) != len(want) {
				t.Fatalf("%s(%v): 长度不一致 got=%v want=%v", s.name, c, got, want)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("%s(%v): 结果错误 got=%v want=%v", s.name, c, got, want)
				}
			}
		}
	}
}

func TestSortsRandom(t *testing.T) {
	r := rand.New(rand.NewSource(42))
	for round := 0; round < 50; round++ {
		n := r.Intn(60)
		src := make([]int, n)
		for i := range src {
			src[i] = r.Intn(200) - 100
		}

		want := append([]int(nil), src...)
		sort.Ints(want)

		for _, s := range allSorts {
			got := append([]int(nil), src...)
			s.fn(got)
			for i := range want {
				if got[i] != want[i] {
					t.Fatalf("%s 随机用例失败\n输入=%v\ngot =%v\nwant=%v", s.name, src, got, want)
				}
			}
		}
	}
}

func BenchmarkShellSort(b *testing.B) {
	src := make([]int, 1000)
	r := rand.New(rand.NewSource(1))
	for i := range src {
		src[i] = r.Intn(10000)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := append([]int(nil), src...)
		ShellSort(s)
	}
}
