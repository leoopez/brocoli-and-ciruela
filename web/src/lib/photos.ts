/** The longest side of a photo once shrunk, in pixels: plenty to judge an item by. */
export const MAX_PHOTO_SIDE = 1600

/** How many photos an item can have. Keep in step with store.MaxItemPhotos. */
export const MAX_ITEM_PHOTOS = 5

/**
 * Shrinks a photo to at most MAX_PHOTO_SIDE pixels on its longest side and
 * returns it as a JPEG, so a phone photo uploads in a moment instead of
 * sending megabytes. Redrawing it also drops its metadata, such as where it
 * was taken. The API cleans photos again whatever it is sent.
 *
 * Rejects if the browser can't read the file as an image.
 */
export async function shrinkPhoto(file: Blob): Promise<Blob> {
  // Turns the photo upright from its EXIF orientation, as browsers show it.
  const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' })
  try {
    const scale = Math.min(1, MAX_PHOTO_SIDE / Math.max(bitmap.width, bitmap.height))
    const canvas = document.createElement('canvas')
    canvas.width = Math.round(bitmap.width * scale)
    canvas.height = Math.round(bitmap.height * scale)
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('canvas is not available')
    // A transparent PNG would turn black as a JPEG.
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height)
    return await new Promise<Blob>((resolve, reject) =>
      canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('could not encode the photo'))), 'image/jpeg', 0.85),
    )
  } finally {
    bitmap.close()
  }
}
