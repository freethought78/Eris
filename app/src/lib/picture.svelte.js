// Choosing a picture for an avatar: pick a file, then pan and zoom it in a
// circle (PictureCrop.svelte, in App.svelte) to choose what shows. The
// server cuts and shrinks it; any size, and animated GIFs, are fine.
class Cropper {
  at = $state(null) // {url, file, resolve}

  // choose asks for a file and the square to keep: {file, crop} or null.
  async choose() {
    const file = await new Promise((resolve) => {
      const input = Object.assign(document.createElement('input'), { type: 'file', accept: 'image/png,image/jpeg,image/webp,image/gif' })
      input.onchange = () => resolve(input.files[0] || null)
      input.oncancel = () => resolve(null)
      input.click()
    })
    if (!file) return null
    const url = URL.createObjectURL(file)
    const crop = await new Promise((resolve) => (this.at = { url, file, resolve }))
    URL.revokeObjectURL(url)
    return crop ? { file, crop } : null
  }

  done(crop) {
    const a = this.at
    this.at = null
    a?.resolve(crop)
  }
}

export const cropper = new Cropper()

// setPicture changes a picture (yours, or a member's for the owner and
// admins), saying what went wrong if it did.
export async function setPicture(conn, memberId = 0) {
  const pick = await cropper.choose()
  if (!pick) return ''
  try {
    await conn.setAvatar(pick.file, pick.crop, memberId)
    return ''
  } catch (err) {
    return err.message
  }
}
