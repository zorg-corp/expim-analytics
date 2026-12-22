package money

import (
	"strconv"
	"strings"

	"expim-analytics/internal/shared/apperr"
)

type Cents int64

const centsPerRuble = 100

func ParseRubles(input string) (Cents, error) {
	value := strings.TrimSpace(input)
	if value == "" {
		return 0, invalid(input)
	}

	negative := false
	switch value[0] {
	case '-':
		negative = true
		value = value[1:]
	case '+':
		value = value[1:]
	}

	value = strings.Map(func(r rune) rune {
		switch r {
		case ' ', ' ', ' ':
			return -1
		default:
			return r
		}
	}, value)
	if value == "" {
		return 0, invalid(input)
	}

	whole, fraction := value, ""
	if index := strings.IndexAny(value, ",."); index >= 0 {
		if index == 0 || index == len(value)-1 {
			return 0, invalid(input)
		}
		if strings.ContainsAny(value[index+1:], ",.") {
			return 0, invalid(input)
		}
		whole, fraction = value[:index], value[index+1:]
	}

	if !digits(whole) {
		return 0, invalid(input)
	}
	if fraction != "" && !digits(fraction) {
		return 0, invalid(input)
	}
	if len(fraction) > 2 {
		return 0, invalid(input)
	}

	fraction += strings.Repeat("0", 2-len(fraction))
	parsed, err := strconv.ParseInt(whole+fraction, 10, 64)
	if err != nil {
		return 0, invalid(input)
	}
	if negative {
		parsed = -parsed
	}
	return Cents(parsed), nil
}

func (c Cents) Format() string {
	negative := c < 0
	var magnitude uint64
	if negative {
		magnitude = uint64(-(c + 1)) + 1
	} else {
		magnitude = uint64(c)
	}

	whole := strconv.FormatUint(magnitude/centsPerRuble, 10)
	fraction := magnitude % centsPerRuble

	var builder strings.Builder
	if negative {
		builder.WriteByte('-')
	}
	for index, digit := range whole {
		if index > 0 && (len(whole)-index)%3 == 0 {
			builder.WriteByte(' ')
		}
		builder.WriteRune(digit)
	}
	builder.WriteByte(',')
	builder.WriteByte(byte('0' + fraction/10))
	builder.WriteByte(byte('0' + fraction%10))
	return builder.String()
}

func (c Cents) String() string {
	return c.Format()
}

func digits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func invalid(input string) error {
	return apperr.Validation("invalid money amount", map[string]any{"input": input})
}
