package util

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// CompareFolded compares strings in lowercase Unicode order without allocating.
func CompareFolded(left, right string) int {
	if !utf8.ValidString(left) || !utf8.ValidString(right) {
		return strings.Compare(strings.ToLower(left), strings.ToLower(right))
	}
	for i, j := 0, 0; i < len(left) && j < len(right); {
		leftRune, leftSize := utf8.DecodeRuneInString(left[i:])
		rightRune, rightSize := utf8.DecodeRuneInString(right[j:])
		leftRune, rightRune = unicode.ToLower(leftRune), unicode.ToLower(rightRune)
		if leftRune < rightRune {
			return -1
		}
		if leftRune > rightRune {
			return 1
		}
		i, j = i+leftSize, j+rightSize
	}
	if len(left) < len(right) {
		return -1
	}
	if len(left) > len(right) {
		return 1
	}
	return 0
}

// NaturalCompare compares digit runs by numeric value without parsing them
// into fixed-width integers. Letters compare case-insensitively; callers can
// use a bytewise comparison as a deterministic tie-breaker.
func NaturalCompare(left, right string) int {
	for i, j := 0, 0; i < len(left) && j < len(right); {
		leftByte, rightByte := left[i], right[j]
		if isASCIIDigit(leftByte) && isASCIIDigit(rightByte) {
			leftEnd, rightEnd := i, j
			for leftEnd < len(left) && isASCIIDigit(left[leftEnd]) {
				leftEnd++
			}
			for rightEnd < len(right) && isASCIIDigit(right[rightEnd]) {
				rightEnd++
			}
			leftNumber := left[i:leftEnd]
			rightNumber := right[j:rightEnd]
			leftSignificant := trimLeadingZeroes(leftNumber)
			rightSignificant := trimLeadingZeroes(rightNumber)
			if len(leftSignificant) != len(rightSignificant) {
				if len(leftSignificant) < len(rightSignificant) {
					return -1
				}
				return 1
			}
			if order := compareBytes(leftSignificant, rightSignificant); order != 0 {
				return order
			}
			if len(leftNumber) != len(rightNumber) {
				if len(leftNumber) < len(rightNumber) {
					return -1
				}
				return 1
			}
			i, j = leftEnd, rightEnd
			continue
		}
		if leftByte < utf8.RuneSelf && rightByte < utf8.RuneSelf {
			leftFolded, rightFolded := asciiLowerByte(leftByte), asciiLowerByte(rightByte)
			if leftFolded < rightFolded {
				return -1
			}
			if leftFolded > rightFolded {
				return 1
			}
			i, j = i+1, j+1
			continue
		}
		leftRune, leftSize := utf8.DecodeRuneInString(left[i:])
		rightRune, rightSize := utf8.DecodeRuneInString(right[j:])
		leftRune, rightRune = unicode.ToLower(leftRune), unicode.ToLower(rightRune)
		if leftRune < rightRune {
			return -1
		}
		if leftRune > rightRune {
			return 1
		}
		i, j = i+leftSize, j+rightSize
	}
	if len(left) < len(right) {
		return -1
	}
	if len(left) > len(right) {
		return 1
	}
	return 0
}

func asciiLowerByte(value byte) byte {
	if value >= 'A' && value <= 'Z' {
		return value + ('a' - 'A')
	}
	return value
}

func isASCIIDigit(value byte) bool { return value >= '0' && value <= '9' }

func trimLeadingZeroes(value string) string {
	for len(value) > 1 && value[0] == '0' {
		value = value[1:]
	}
	return value
}

func compareBytes(left, right string) int {
	for i := 0; i < len(left) && i < len(right); i++ {
		if left[i] < right[i] {
			return -1
		}
		if left[i] > right[i] {
			return 1
		}
	}
	return 0
}
