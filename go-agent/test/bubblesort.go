package main

// BubbleSort 冒泡排序（升序），原地排序，会修改传入的切片。
// 时间复杂度：O(n^2)；最好情况（已有序）：O(n)；空间复杂度：O(1)；稳定排序。
func BubbleSort(nums []int) {
	n := len(nums)
	for i := 0; i < n-1; i++ {
		swapped := false // 本轮是否发生过交换
		// 每轮结束后，最大的元素已经"冒"到末尾，因此只需比较到 n-1-i
		for j := 0; j < n-1-i; j++ {
			if nums[j] > nums[j+1] {
				nums[j], nums[j+1] = nums[j+1], nums[j]
				swapped = true
			}
		}
		// 一次交换都没有，说明已经有序，可以提前退出
		if !swapped {
			break
		}
	}
}

// BubbleSortOptimized 进一步优化：记录最后一次交换的位置，
// 该位置之后的元素已经有序，下一轮只比较到这里。
func BubbleSortOptimized(nums []int) {
	n := len(nums)
	end := n - 1 // 本轮比较的右边界
	for end > 0 {
		lastSwap := 0
		for j := 0; j < end; j++ {
			if nums[j] > nums[j+1] {
				nums[j], nums[j+1] = nums[j+1], nums[j]
				lastSwap = j
			}
		}
		end = lastSwap // lastSwap 及之后都已有序
	}
}
