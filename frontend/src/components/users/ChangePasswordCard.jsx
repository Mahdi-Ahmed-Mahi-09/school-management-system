import { useForm } from 'react-hook-form'
import { KeyRound, ShieldCheck } from 'lucide-react'
import { applyFieldErrors, getErrorMessage } from '../../api/client'
import { profileApi } from '../../api/services'
import { useAuth } from '../../hooks/useAuth'
import { formatRelative } from '../../lib/utils'
import { rules } from '../../lib/validation'
import { Button } from '../ui/Button'
import { Alert, Card, CardHeader } from '../ui/Display'
import { PasswordInput } from '../ui/Field'
import { useToast } from '../ui/Toast'
import { PasswordStrength } from './PasswordStrength'

/** The signed-in user's password change (Feature 01): the current password is required. */
export function ChangePasswordCard({ user }) {
  const { applySession } = useAuth()
  const toast = useToast()
  const {
    register,
    handleSubmit,
    setError,
    reset,
    watch,
    formState: { errors, isSubmitting },
  } = useForm({ defaultValues: { current_password: '', new_password: '', confirm_password: '' } })
  const newPassword = watch('new_password')

  const onSubmit = async (values) => {
    try {
      // The API rotates the session cookie and signs out other devices.
      const payload = await profileApi.changePassword(values)
      applySession(payload)
      reset()
      toast.success('Password changed', 'Other devices have been signed out.')
    } catch (err) {
      if (!applyFieldErrors(err, setError, ['current_password', 'new_password', 'confirm_password'])) {
        toast.error('Could not change your password', getErrorMessage(err))
      }
    }
  }

  return (
    <Card>
      <CardHeader
        title="Change password"
        description={`Last changed ${formatRelative(user.password_changed_at).toLowerCase()}.`}
      />
      <form onSubmit={handleSubmit(onSubmit)} noValidate>
        <div className="space-y-5 p-5 sm:p-6">
          {user.must_change_password && (
            <Alert tone="warning" icon={KeyRound} title="A new password is required">
              You're using a temporary password set by an administrator.
            </Alert>
          )}
          <PasswordInput
            label="Current password"
            autoComplete="current-password"
            error={errors.current_password?.message}
            {...register('current_password', { required: 'Enter your current password.' })}
          />
          <div className="space-y-2">
            <PasswordInput
              label="New password"
              autoComplete="new-password"
              hint="At least 8 characters, including a letter and a number."
              error={errors.new_password?.message}
              {...register('new_password', rules.password)}
            />
            <PasswordStrength password={newPassword} />
          </div>
          <PasswordInput
            label="Confirm new password"
            autoComplete="new-password"
            error={errors.confirm_password?.message}
            {...register('confirm_password', {
              required: 'Confirm your new password.',
              validate: (v) => v === newPassword || 'Passwords do not match.',
            })}
          />
          <p className="flex items-start gap-2 rounded-lg bg-slate-50 px-3 py-2.5 text-[13px] text-slate-600">
            <ShieldCheck className="mt-0.5 size-4 shrink-0 text-slate-400" aria-hidden="true" />
            Changing your password signs you out on every other device.
          </p>
        </div>
        <div className="flex justify-end border-t border-slate-100 px-5 py-4 sm:px-6">
          <Button type="submit" loading={isSubmitting}>
            Update password
          </Button>
        </div>
      </form>
    </Card>
  )
}
