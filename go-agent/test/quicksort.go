package main

// QuickSort 快速排序（升序，工程实用版）。
//
// 思路：分治。选一个基准 pivot，把区间划分成"≤ pivot"和"≥ pivot"两段，
// 再分别递归排序；当区间长度 ≤ 12 时改用插入排序（小区间上插入排序常数更小）。
//
// 优化点：
//  1. 三数取中（lo / mid / hi 的中位数）作 pivot，避免有序输入退化；
//  2. Hoare 划分（双指针相向扫描），交换次数比 Lomuto 少；
//  3. 小区间用插入排序收尾，减少递归层数。
//
// 平均时间 O(n log n)，最坏 O(n^2)（极少触发），空间 O(log n)（递归栈），不稳定排序。
func QuickSort(nums []int) {
	quickSort(nums, 0, len(nums)-1)
}

const insertionCutoff = 12

func quickSort(nums []int, lo, hi int) {
	// 小区间用插入排序：递归开销小、缓存友好
	if hi-lo+1 <= insertionCutoff {
		insertionSortRange(nums, lo, hi)
		return
	}

	p := partitionHoare(nums, lo, hi)
	// Hoare 划分保证 nums[lo..p] <= nums[p+1..hi]，且 lo <= p < hi
	quickSort(nums, lo, p)
	quickSort(nums, p+1, hi)
}

// partitionHoare 双指针相向扫描划分，返回分界下标 p：
// 划分后 nums[lo..p] 的元素都 <= nums[p+1..hi] 的元素。
func partitionHoare(nums []int, lo, hi int) int {
	pivot := medianOfThree(nums, lo, hi) // 中位数已被交换到 nums[lo]
	i, j := lo-1, hi+1

	for {
		// 从左找 >= pivot 的元素
		for {
			i++
			if nums[i] >= pivot {
				break
			}
		}
		// 从右找 <= pivot 的元素
		for {
			j--
			if nums[j] <= pivot {
				break
			}
		}

		if i >= j {
			return j
		}
		nums[i], nums[j] = nums[j], nums[i]
	}
}

// medianOfThree 对 nums[lo]、nums[mid]、nums[hi] 排序，并把中位数交换到 nums[lo]，
// 返回其值作为 pivot。这样能有效避开"已有序 / 完全逆序"输入的 O(n^2) 退化。
func medianOfThree(nums []int, lo, hi int) int {
	mid := lo + (hi-lo)/2
	if nums[mid] < nums[lo] {
		nums[lo], nums[mid] = nums[mid], nums[lo]
	}
	if nums[hi] < nums[lo] {
		nums[lo], nums[hi] = nums[hi], nums[lo]
	}
	if nums[hi] < nums[mid] {
		nums[mid], nums[hi] = nums[hi], nums[mid]
	}
	// 此时 nums[lo] <= nums[mid] <= nums[hi]，把中位数换到 lo
	nums[lo], nums[mid] = nums[mid], nums[lo]
	return nums[lo]
}

// insertionSortRange 对 nums[lo..hi] 做插入排序（闭区间）。
func insertionSortRange(nums []int, lo, hi int) {
	for i := lo + 1; i <= hi; i++ {
		tmp := nums[i]
		j := i - 1
		for j >= lo && nums[j] > tmp {
			nums[j+1] = nums[j]
			j--
		}
		nums[j+1] = tmp
	}
}

// QuickSortLomuto 经典教科书版：取区间末尾元素作 pivot，单指针扫描。
// 代码最简洁、最好理解，但已有序输入会退化成 O(n^2)。
func QuickSortLomuto(nums []int) {
	lomuto(nums, 0, len(nums)-1)
}

func lomuto(nums []int, lo, hi int) {
	if lo >= hi {
		return
	}
	pivot := nums[hi]
	i := lo // nums[lo..i-1] 都 < pivot
	for j := lo; j < hi; j++ {
		if nums[j] < pivot {
			nums[i], nums[j] = nums[j], nums[i]
			i++
		}
	}
	nums[i], nums[hi] = nums[hi], nums[i] // pivot 落位
	lomuto(nums, lo, i-1)
	lomuto(nums, i+1, hi)
}

// QuickSortThreeWay 三路划分（荷兰国旗）：把区间分成 < pivot、== pivot、> pivot 三段，
// 中间相等的一段整体跳过。大量重复元素时接近 O(n)，性能远好于两路快排。
func QuickSortThreeWay(nums []int) {
	threeWay(nums, 0, len(nums)-1)
}

func threeWay(nums []int, lo, hi int) {
	if lo >= hi {
		return
	}
	pivot := nums[lo+(hi-lo)/2]

	// 不变式：nums[lo..lt-1] < pivot，nums[lt..i-1] == pivot，nums[gt+1..hi] > pivot
	lt, i, gt := lo, lo, hi
	for i <= gt {
		switch {
		case nums[i] < pivot:
			nums[lt], nums[i] = nums[i], nums[lt]
			lt++
			i++
		case nums[i] > pivot:
			nums[i], nums[gt] = nums[gt], nums[i]
			gt-- // 换过来的元素还没检查，i 不能自增
		default:
			i++
		}
	}

	// nums[lt..gt] 已全部等于 pivot，无需再排
	threeWay(nums, lo, lt-1)
	threeWay(nums, gt+1, hi)
}
