package main

// sortFunc 把"算法名 + 实现"打包，便于统一测试与演示。
type sortFunc struct {
	name string
	fn   func([]int)
}

// allSorts 已实现的全部排序算法；新增算法只需在这里登记一行，
// main.go 的演示和 *_test.go 的对拍测试会自动覆盖到。
var allSorts = []sortFunc{
	{"冒泡排序(基础)", BubbleSort},
	{"冒泡排序(优化)", BubbleSortOptimized},
	{"希尔排序(Knuth)", ShellSort},
	{"希尔排序(n/2)", ShellSortHalf},
	{"快速排序(Hoare+三数取中)", QuickSort},
	{"快速排序(Lomuto)", QuickSortLomuto},
	{"快速排序(三路划分)", QuickSortThreeWay},
}
