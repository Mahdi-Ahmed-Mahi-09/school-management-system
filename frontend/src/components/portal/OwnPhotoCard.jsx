import { useState } from 'react'
import { getErrorMessage } from '../../api/client'
import { Button } from '../ui/Button'
import { Card } from '../ui/Display'
import { PhotoPicker } from '../ui/PhotoPicker'
import { useToast } from '../ui/Toast'

/**
 * The signed-in person's own photo (student or teacher portal): pick, crop
 * and resize in the browser, then save or remove through `api`
 * (`{ uploadPhoto(blob), removePhoto() }`), which the server validates.
 */
export function OwnPhotoCard({ person, api, onSaved }) {
  const toast = useToast()
  const [photo, setPhoto] = useState({ blob: null, remove: false })
  const [busy, setBusy] = useState(false)
  const save = async () => {
    setBusy(true)
    try {
      const saved = photo.blob ? await api.uploadPhoto(photo.blob) : await api.removePhoto()
      setPhoto({ blob: null, remove: false })
      toast.success(photo.blob ? 'Photo updated' : 'Photo removed')
      onSaved(saved)
    } catch (err) {
      toast.error("Couldn't update your photo", getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Card className="p-5 sm:p-6">
      <PhotoPicker record={person} fullName={person.full_name} label="Profile photo" value={photo} onChange={setPhoto} disabled={busy} />
      {(photo.blob || photo.remove) && (
        <div className="mt-4 flex justify-end gap-2">
          <Button variant="secondary" size="sm" onClick={() => setPhoto({ blob: null, remove: false })} disabled={busy}>Cancel</Button>
          <Button size="sm" loading={busy} onClick={save}>{photo.blob ? 'Save photo' : 'Remove photo'}</Button>
        </div>
      )}
    </Card>
  )
}
