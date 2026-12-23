package layout

// DropProjectiveTransforms clears the plane projection from every op so the
// op keeps only its baked affine transform. Paginating PDF backends cannot
// draw a projective quad as one filled rect, and their contract is the
// affine flatten of the 3D matrix: the images of the origin and the two unit
// vectors through the camera divide, applied to the whole box
// (flatten3D). Image and web consumers keep the true projection, and so do the
// image ops of a backend that asks for them.
func DropProjectiveTransforms(ops []Op, keepImages bool) {
	for idx := range ops {
		if keepImages && ops[idx].Kind == OpImage {
			continue
		}

		ops[idx].clearProjectiveTransform()
	}
}
