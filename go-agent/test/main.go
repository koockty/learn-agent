package main

import (
	"fmt"
	"sort"
)

func copySlice(s []int) []int {
	c := make([]int, len(s))
	copy(c, s)
	return c
}

// check 用标准库排序结果作为基准，校验排序函数是否正确。
func check(name string, got, want []int) bool {
	if len(got) != len(want) {
		fmt.Printf("    [FAIL] %s 长度不一致\n", name)
		return false
	}
	for i := range want {
		if got[i] != want[i] {
			fmt.Printf("    [FAIL] %s 结果错误\n", name)
			return false
		}
	}
	return true
}

func main() {
	cases := [][]int{
		{5, 2, 9, 1, 5, 6},
		{},
		{1},
		{3, 1, 2},
		{1, 2, 3, 4, 5},
		{5, 4, 3, 2, 1},
		{-3, 0, -100, 42, 7},
		{7, 7, 7, 7, 1, 7},
	}

	for _, c := range cases {
		want := copySlice(c)
		sort.Ints(want)

		fmt.Printf("原数组: %v\n", c)
		allOK := true
		for _, s := range allSorts {
			got := copySlice(c)
			s.fn(got)
			allOK = check(s.name, got, want) && allOK
			fmt.Printf("    %-26s %v\n", s.name+":", got)
		}
		if allOK {
			fmt.Printf("  校验结果: 全部通过 ✅\n\n")
		} else {
			fmt.Printf("  校验结果: 存在错误 ❌\n\n")
		}
	}
}
