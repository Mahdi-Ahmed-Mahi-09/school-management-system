import { useState } from 'react'
import { Archive, Send, Trash2 } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { routinesApi } from '../../api/services'
import { routineTitle } from '../../lib/routines'
import { PublishCheckList as CheckList } from './PublishCheckList'
import { ConfirmDialog } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { useToast } from '../ui/Toast'

/**
 * Publish (with the validation summary), archive (with an optional reason)
 * and delete-draft dialogs for routines.
 */
export function useRoutineActions({ onChanged, onDeleted } = {}) {
  const toast = useToast()
  const [dialog, setDialog] = useState(null) // { kind, routine, check?, reason }
  const [busy, setBusy] = useState(false)

  const close = () => !busy && setDialog(null)
  const run = async (fn, success, errorTitle, after) => {
    setBusy(true)
    try {
      const res = await fn()
      toast.success(...success)
      setDialog(null)
      after?.(res)
    } catch (err) {
      toast.error(errorTitle, getErrorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const publish = (routine) => {
    setDialog({ kind: 'publish', routine, check: null })
    routinesApi
      .publishCheck(routine.id)
      .then((check) => setDialog((d) => (d?.kind === 'publish' ? { ...d, check } : d)))
      .catch((err) => {
        toast.error("Couldn't check the routine", getErrorMessage(err))
        setDialog(null)
      })
  }

  let dialogs = null
  if (dialog?.kind === 'publish') {
    const { routine, check } = dialog
    dialogs = (
      <ConfirmDialog
        open
        tone="brand"
        icon={Send}
        title={`Publish ${routineTitle(routine)}?`}
        description="Teachers will see their periods in this routine. Later changes need a reason and are kept in the routine's history."
        confirmLabel="Publish routine"
        confirmDisabled={!check?.ready}
        loading={busy}
        onClose={close}
        onConfirm={() => run(() => routinesApi.publish(routine.id), ['Routine published', `${routineTitle(routine)} is now published.`], "Couldn't publish the routine", onChanged)}
      >
        <CheckList check={check} />
      </ConfirmDialog>
    )
  } else if (dialog?.kind === 'archive') {
    const { routine, reason } = dialog
    dialogs = (
      <ConfirmDialog
        open
        tone="danger"
        icon={Archive}
        title={`Archive ${routineTitle(routine)}?`}
        description="The routine is kept as history and can no longer be edited. Its teachers and rooms become free for a new routine."
        confirmLabel="Archive routine"
        loading={busy}
        onClose={close}
        onConfirm={() => run(() => routinesApi.archive(routine.id, reason ?? ''), ['Routine archived', 'It is kept as history.'], "Couldn't archive the routine", onChanged)}
      >
        <TextArea className="mt-4 text-left" label="Reason (optional)" rows={2} maxLength={500} value={reason ?? ''}
          onChange={(e) => setDialog((d) => ({ ...d, reason: e.target.value }))} />
      </ConfirmDialog>
    )
  } else if (dialog?.kind === 'remove') {
    const { routine } = dialog
    dialogs = (
      <ConfirmDialog
        open
        tone="danger"
        icon={Trash2}
        title={`Delete the draft ${routineTitle(routine)}?`}
        description="The draft and all its periods are removed. Published routines are archived instead, never deleted."
        confirmLabel="Delete draft"
        loading={busy}
        onClose={close}
        onConfirm={() => run(() => routinesApi.remove(routine.id), ['Draft deleted', routineTitle(routine)], "Couldn't delete the draft", onDeleted ?? onChanged)}
      />
    )
  }

  return {
    publish,
    archive: (routine) => setDialog({ kind: 'archive', routine, reason: '' }),
    remove: (routine) => setDialog({ kind: 'remove', routine }),
    dialogs,
  }
}
