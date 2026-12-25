// Package jan builds and checks the in-store JAN-13 codes attached to tools.
//
// Layout: "20" + 6-digit tool type number + 4-digit unit number + check digit.
package jan

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	prefix  = "20"
	maxType = 999999
	maxUnit = 9999
)

// Normalize turns full-width input (typed with the Japanese IME on) into
// half-width characters and trims surrounding spaces.
func Normalize(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case r >= '！' && r <= '～':
			return r - 0xFEE0
		case r == '　':
			return ' '
		}
		return r
	}, s)
	return strings.TrimSpace(s)
}

// CheckDigit returns the JAN/EAN-13 check digit for 12 digits.
func CheckDigit(d12 string) (int, error) {
	if len(d12) != 12 || !allDigits(d12) {
		return 0, errors.New("12桁の数字が必要です")
	}
	sum := 0
	for i, c := range d12 {
		weight := 1
		if i%2 == 1 {
			weight = 3
		}
		sum += int(c-'0') * weight
	}
	return (10 - sum%10) % 10, nil
}

// Build returns the 13-digit code of one unit of a tool type.
func Build(typeNo, unitNo int) (string, error) {
	if typeNo < 1 || typeNo > maxType {
		return "", fmt.Errorf("工具の種類の番号が範囲外です: %d", typeNo)
	}
	if unitNo < 1 || unitNo > maxUnit {
		return "", fmt.Errorf("個体番号が範囲外です: %d", unitNo)
	}
	body := fmt.Sprintf("%s%06d%04d", prefix, typeNo, unitNo)
	check, err := CheckDigit(body)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s%d", body, check), nil
}

// IsToolCode reports whether s is a well-formed in-store tool code.
func IsToolCode(s string) bool {
	if len(s) != 13 || !allDigits(s) || !strings.HasPrefix(s, prefix) {
		return false
	}
	check, err := CheckDigit(s[:12])
	return err == nil && int(s[12]-'0') == check
}

// Split returns the numbers a tool code was built from.
func Split(code string) (typeNo, unitNo int, ok bool) {
	if !IsToolCode(code) {
		return 0, 0, false
	}
	typeNo, _ = strconv.Atoi(code[2:8])
	unitNo, _ = strconv.Atoi(code[8:12])
	return typeNo, unitNo, typeNo > 0 && unitNo > 0
}

func allDigits(s string) bool {
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return s != ""
}
