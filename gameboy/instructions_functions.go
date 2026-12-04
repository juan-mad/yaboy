package gameboy

// Adds up two unsigned 8 bit variables. Returns the value of the
// sum and the carry array
func AddUnsigned8(a, b uint8) (result uint8, halfCarry, carry bool) {
	sum := uint16(a) + uint16(b)

	result = uint8(sum)
	halfCarry = (a&0x0F)+(b&0x0F) > 0x0F
	carry = sum > 0xFF
	return result, halfCarry, carry
}

func SubstractUnsigned8(a, b uint8) (result uint8, halfCarry, carry bool) {
	return a - b, (a & 0x0F) < (b & 0x0F), a < b
}

func SubstractUnsigned8Carry(a, b uint8, carry bool) (result uint8, halfCarry, carryOut bool) {
	subtrahend := uint16(b)
	lowSubtrahend := (b & 0x0F)
	if carry {
		subtrahend = subtrahend + 1
		lowSubtrahend = lowSubtrahend + 1
	}

	return uint8(uint16(a) - subtrahend), (a & 0x0F) < lowSubtrahend, uint16(a) < subtrahend
}

func AddUnsigned8Carry(a, b uint8, carry bool) (result uint8, halfCarry, carryOut bool) {
	sum := uint16(a) + uint16(b)
	lowNibbleSum := (a & 0x0F) + (b & 0x0F)
	if carry {
		sum = sum + 1
		lowNibbleSum = lowNibbleSum + 1
	}

	return uint8(sum), lowNibbleSum > 0x0F, sum > 0xFF
}

// RotateLeft shifts the input value 1 bit to the left, and puts the carry flag
// into the bit 0 position
func RotateLeft(a uint8, carry bool) (result uint8, top_bit bool) {
	top_bit = (a >> 7) == 0b1
	result = a << 1
	if carry {
		result = result | 0b1
	}

	return result, top_bit
}

// RotateRight shifts the input value 1 bit to the right, and puts the carry flag
// into the bit 0 position
func RotateRight(a uint8, carry bool) (result uint8, bottom_bit bool) {
	bottom_bit = (a & 0b1) == 0b1
	result = a >> 1
	if carry {
		result = result | (0b1 << 7)
	}

	return result, bottom_bit
}

// RotateLeftCircular shifts the input value 1 bit to the left, and puts the original
// 7th bit in the place of the new 0th bit
func RotateLeftCircular(a uint8) (result uint8, top_bit bool) {
	top_bit = (a >> 7) == 0b1
	result = (a << 1) | (a >> 7)

	return result, top_bit
}

// RotateRightCircular shifts the input value 1 bit to the right, and puts the original
// 0th bit in the place of the new 7th bit
func RotateRightCircular(a uint8) (result uint8, bottom_bit bool) {
	bottom_bit = (a & 0b1) == 0b1
	result = (a >> 1) | (a << 7)

	return result, bottom_bit
}

// ShiftLeftArithmetic shifts the input value 1 bit to the left. The 7th bit becomes
// the carry flag; the 0th bit is always 0.
func ShiftLeftArithmetic(a uint8) (result uint8, carry bool) {
	carry = (a >> 7) == 0b1
	result = a << 1

	return result, carry
}

// ShiftRightArithmetic shifts the input value 1 bit to the right. The 0th bit becomes
// the carry flag; the 7th bit remains unchanged.
func ShiftRightArithmetic(a uint8) (result uint8, carry bool) {
	carry = (a & 0b1) == 0b1
	result = (a >> 1) | (a & 0b10000000)

	return result, carry
}

// ShiftRightLogically shifts the input value 1 bit to the right. The 0th bit becomes
// the carry flag; the 7th bit is always 0.
func ShiftRightLogically(a uint8) (result uint8, carry bool) {
	carry = (a & 0b1) == 0b1
	result = (a >> 1)

	return result, carry
}

func SwapNibbles(a uint8) uint8 {
	return (a >> 4) | ((a & 0xF) << 4)
}

// TestBit checks whether the bit of a in the position-th place is zero. Returns true if
// it is, returns false if it is not.
func TestBit(a, position uint8) bool {
	return ((a >> position) & 0b1) == 0
}

// ClearBit returns the provided byte with its position-th bit set to 0.
func ClearBit(a, position uint8) uint8 {
	switch position {
	case 0:
		return a & 0b11111110
	case 1:
		return a & 0b11111101
	case 2:
		return a & 0b11111010
	case 3:
		return a & 0b11110111
	case 4:
		return a & 0b11101111
	case 5:
		return a & 0b11011111
	case 6:
		return a & 0b10111111
	case 7:
		return a & 0b01111111
	default:
		panic("not valid bit position!")
	}
}

// SetBit returns the provided byte with its position-th bit set to 1.
func SetBit(a, position uint8) uint8 {
	return a | (0b1 << position)
}
