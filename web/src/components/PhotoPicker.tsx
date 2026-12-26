import { useEffect, useId, useRef, useState, type ChangeEvent } from 'react'
import { MAX_ITEM_PHOTOS, shrinkPhoto } from '../lib/photos'

/** A photo chosen for an item, shrunk and ready to upload. */
export interface PickedPhoto {
  key: string
  name: string
  blob: Blob
}

let nextKey = 0

/**
 * Lets the owner pick up to MAX_ITEM_PHOTOS photos, with previews. Photos are
 * shrunk as they are picked, so a file the browser can't read is reported
 * here instead of failing the upload later.
 */
export function PhotoPicker({ photos, onChange }: { photos: PickedPhoto[]; onChange: (photos: PickedPhoto[]) => void }) {
  const inputId = useId()
  const [busy, setBusy] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)
  const room = MAX_ITEM_PHOTOS - photos.length

  async function onPick(e: ChangeEvent<HTMLInputElement>) {
    const files = Array.from(e.currentTarget.files ?? [])
    e.currentTarget.value = '' // so picking the same file again still fires
    if (files.length === 0) return
    setBusy(true)
    const problems: string[] = []
    if (files.length > room) problems.push(`An item can have ${MAX_ITEM_PHOTOS} photos, so only the first ${room} were added.`)
    const picked: PickedPhoto[] = []
    for (const file of files.slice(0, room)) {
      try {
        picked.push({ key: `photo-${nextKey++}`, name: file.name, blob: await shrinkPhoto(file) })
      } catch {
        problems.push(`${file.name} couldn't be read as a photo. Try a JPEG or PNG.`)
      }
    }
    setBusy(false)
    setProblem(problems.join(' ') || null)
    onChange([...photos, ...picked])
  }

  return (
    <div className="field">
      <label htmlFor={inputId}>
        Photos <span className="hint">(optional, up to {MAX_ITEM_PHOTOS})</span>
      </label>
      {photos.length > 0 && (
        <ul className="photo-grid" aria-label="Chosen photos">
          {photos.map((p, i) => (
            <li key={p.key}>
              <Preview blob={p.blob} alt={`Photo ${i + 1}: ${p.name}`} />
              <button
                type="button"
                className="photo-remove"
                aria-label={`Remove ${p.name}`}
                onClick={() => onChange(photos.filter((other) => other.key !== p.key))}
              >
                ×
              </button>
            </li>
          ))}
        </ul>
      )}
      <input
        id={inputId}
        type="file"
        accept="image/*"
        multiple
        disabled={busy || room === 0}
        onChange={onPick}
        aria-describedby={`${inputId}-hint`}
      />
      <span id={`${inputId}-hint`} className="hint">
        {busy ? 'Preparing photos…' : 'A clear photo helps an association see the item is what they need.'}
      </span>
      {problem && (
        <p className="form-error" role="alert">
          {problem}
        </p>
      )}
    </div>
  )
}

/** Shows a picked photo from memory, freeing it when it's removed. */
function Preview({ blob, alt }: { blob: Blob; alt: string }) {
  const img = useRef<HTMLImageElement>(null)
  useEffect(() => {
    const url = URL.createObjectURL(blob)
    if (img.current) img.current.src = url
    return () => URL.revokeObjectURL(url)
  }, [blob])
  return <img ref={img} alt={alt} />
}
