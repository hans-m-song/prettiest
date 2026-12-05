package nativesyntax

import (
	"context"

	"github.com/odvcencio/gotreesitter"
)

const cancelCheckMask = (64 << 10) - 1

func replacementEdit(ctx context.Context, oldSource, newSource []byte) (gotreesitter.InputEdit, error) {
	prefix := 0
	for prefix < len(oldSource) && prefix < len(newSource) && oldSource[prefix] == newSource[prefix] {
		if prefix&cancelCheckMask == 0 {
			if err := ctx.Err(); err != nil {
				return gotreesitter.InputEdit{}, err
			}
		}
		prefix++
	}
	for prefix > 0 && (insideRune(oldSource, prefix) || insideRune(newSource, prefix)) {
		if prefix&cancelCheckMask == 0 {
			if err := ctx.Err(); err != nil {
				return gotreesitter.InputEdit{}, err
			}
		}
		prefix--
	}
	oldEnd, newEnd := len(oldSource), len(newSource)
	for oldEnd > prefix && newEnd > prefix && oldSource[oldEnd-1] == newSource[newEnd-1] {
		if oldEnd&cancelCheckMask == 0 {
			if err := ctx.Err(); err != nil {
				return gotreesitter.InputEdit{}, err
			}
		}
		oldEnd--
		newEnd--
	}
	for oldEnd < len(oldSource) && (insideRune(oldSource, oldEnd) || insideRune(newSource, newEnd)) {
		if oldEnd&cancelCheckMask == 0 {
			if err := ctx.Err(); err != nil {
				return gotreesitter.InputEdit{}, err
			}
		}
		oldEnd++
		newEnd++
	}
	start, err := advancePoint(ctx, gotreesitter.Point{}, oldSource[:prefix])
	if err != nil {
		return gotreesitter.InputEdit{}, err
	}
	oldPoint, err := advancePoint(ctx, start, oldSource[prefix:oldEnd])
	if err != nil {
		return gotreesitter.InputEdit{}, err
	}
	newPoint, err := advancePoint(ctx, start, newSource[prefix:newEnd])
	if err != nil {
		return gotreesitter.InputEdit{}, err
	}
	return gotreesitter.InputEdit{
		StartByte: uint32(prefix), OldEndByte: uint32(oldEnd), NewEndByte: uint32(newEnd),
		StartPoint: start, OldEndPoint: oldPoint, NewEndPoint: newPoint,
	}, nil
}

func insideRune(source []byte, offset int) bool {
	return offset < len(source) && source[offset]&0xc0 == 0x80
}

func advancePoint(ctx context.Context, point gotreesitter.Point, source []byte) (gotreesitter.Point, error) {
	for i, value := range source {
		if i&cancelCheckMask == 0 {
			if err := ctx.Err(); err != nil {
				return gotreesitter.Point{}, err
			}
		}
		if value == '\n' {
			point.Row++
			point.Column = 0
		} else {
			point.Column++
		}
	}
	return point, ctx.Err()
}
