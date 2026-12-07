package main

// ShellSort 希尔排序（升序），是插入排序的改进版：按增量分组做插入排序，
// 增量逐渐缩小到 1，最后一次就是普通插入排序（此时数组已接近有序，很快）。
// 采用 Knuth 增量序列 h = 1, 4, 13, 40, ...（h = 3h + 1）。
// 时间复杂度：与增量序列有关，Knuth 序列约 O(n^1.5)；空间复杂度 O(1)；不稳定排序。
func ShellSort(nums []int) {
	n := len(nums)
	if n < 2 {
		return
	}

	// 计算初始增量：不超过 n/3 的最大 Knuth 数
	h := 1
	for h < n/3 {
		h = 3*h + 1
	}

	// 增量依次缩小：h -> 1
	for ; h >= 1; h = (h - 1) / 3 {
		// 对每个以 h 为间隔的子序列做插入排序
		for i := h; i < n; i++ {
			tmp := nums[i]
			j := i
			// 比 tmp 大的元素整体后移 h 位
			for j >= h && nums[j-h] > tmp {
				nums[j] = nums[j-h]
				j -= h
			}
			nums[j] = tmp
		}
	}
}

// ShellSortHalf 使用最朴素的折半增量序列 n/2, n/4, ..., 1。
// 写法最直观，适合配合 ShellSort 对比理解增量序列的影响。
func ShellSortHalf(nums []int) {
	n := len(nums)
	for gap := n / 2; gap > 0; gap /= 2 {
		for i := gap; i < n; i++ {
			tmp := nums[i]
			j := i
			for j >= gap && nums[j-gap] > tmp {
				nums[j] = nums[j-gap]
				j -= gap
			}
			nums[j] = tmp
		}
	}
}
