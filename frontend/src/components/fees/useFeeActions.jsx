import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Archive, GitBranchPlus, Send, Trash2 } from 'lucide-react'
import { getErrorMessage } from '../../api/client'
import { feeStructuresApi } from '../../api/services'
import { ConfirmDialog } from '../ui/Modal'
import { TextArea } from '../ui/Sections'
import { useToast } from '../ui/Toast'
import { FeeCheckList } from './FeeCheckList'

/**
 * Publish (with the validation summary), archive (optional reason), start a
 * revision and delete-draft dialogs for fee structures.
 */
export function useFeeActions({ onChanged, onDeleted } = {}) {
  const toast = useToast()
  const navigate = useNavigate()
  const [dialog, setDialog] = useState(null)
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

  const publish = (s) => {
    setDialog({ kind: 'publish', s, check: null })
    feeStructuresApi
      .publishCheck(s.id)
      .then((check) => setDialog((d) => (d?.kind === 'publish' ? { ...d, check } : d)))
      .catch((err) => {
        toast.error("Couldn't check the fee structure", getErrorMessage(err))
        setDialog(null)
      })
  }

  let dialogs = null
  if (dialog?.kind === 'publish') {
    const { s, check } = dialog
    dialogs = (
      <ConfirmDialog open tone="brand" icon={Send} title={`Publish ${s.name}?`} loading={busy} confirmDisabled={!check?.ready} confirmLabel="Publish fee structure"
        description="It becomes the official fee policy for its class and academic year. Published fees can't be edited; changes are made in a revision."
        onClose={close}
        onConfirm={() => run(() => feeStructuresApi.publish(s.id), ['Fee structure published', s.name], "Couldn't publish the fee structure", onChanged)}>
        <FeeCheckList check={check} />
      </ConfirmDialog>
    )
  } else if (dialog?.kind === 'archive') {
    const { s, reason } = dialog
    dialogs = (
      <ConfirmDialog open icon={Archive} title={`Archive ${s.name}?`} loading={busy} confirmLabel="Archive"
        description="It is no longer the fee policy for new billing, but stays readable as history and can't be edited."
        onClose={close}
        onConfirm={() => run(() => feeStructuresApi.archive(s.id, reason), ['Fee structure archived', 'It is kept as history.'], "Couldn't archive the fee structure", onChanged)}>
        <TextArea className="mt-4 text-left" label="Reason (optional)" rows={2} maxLength={500} value={reason}
          onChange={(e) => setDialog((d) => ({ ...d, reason: e.target.value }))} />
      </ConfirmDialog>
    )
  } else if (dialog?.kind === 'revise') {
    const { s } = dialog
    dialogs = (
      <ConfirmDialog open tone="brand" icon={GitBranchPlus} title={`Revise ${s.name}?`} loading={busy} confirmLabel="Create revision"
        description={`A draft copy (revision ${s.revision + 1}) is created with the same items and installments. The published structure stays in force until the revision is published, which then archives it.`}
        onClose={close}
        onConfirm={() => run(() => feeStructuresApi.revise(s.id), ['Revision created', 'Edit the draft, then publish it.'], "Couldn't create a revision",
          (r) => navigate(`/fees/structures/${r.id}`))} />
    )
  } else if (dialog?.kind === 'remove') {
    const { s } = dialog
    dialogs = (
      <ConfirmDialog open icon={Trash2} title={`Delete the draft ${s.name}?`} loading={busy} confirmLabel="Delete draft"
        description="The draft, its fee items and installment plans are removed. Published structures are archived instead, never deleted."
        onClose={close}
        onConfirm={() => run(() => feeStructuresApi.remove(s.id), ['Draft deleted', s.name], "Couldn't delete the draft", onDeleted ?? onChanged)} />
    )
  }

  return {
    publish,
    archive: (s) => setDialog({ kind: 'archive', s, reason: '' }),
    revise: (s) => setDialog({ kind: 'revise', s }),
    remove: (s) => setDialog({ kind: 'remove', s }),
    dialogs,
  }
}
