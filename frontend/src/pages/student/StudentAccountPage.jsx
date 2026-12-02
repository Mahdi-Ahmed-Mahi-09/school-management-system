import { useForm } from 'react-hook-form'
import { Phone, Save } from 'lucide-react'
import { applyFieldErrors, getErrorMessage } from '../../api/client'
import { studentApi } from '../../api/services'
import { useStudent } from '../../components/student/StudentPortal'
import { ChangePasswordCard } from '../../components/users/ChangePasswordCard'
import { Button } from '../../components/ui/Button'
import { Card, CardHeader, PageHeader, StatusBadge } from '../../components/ui/Display'
import { Input } from '../../components/ui/Field'
import { useToast } from '../../components/ui/Toast'
import { useAuth } from '../../hooks/useAuth'
import { formatDate, formatRelative } from '../../lib/utils'
import { rules } from '../../lib/validation'

/** The student's login account: details, phone and password (Feature 01). */
export default function StudentAccountPage() {
  const { user, refresh } = useAuth()
  const { account, reload } = useStudent()
  const toast = useToast()
  const { register, handleSubmit, setError, reset, formState: { errors, isSubmitting, isDirty } } = useForm({ defaultValues: { phone: account.phone ?? '' } })
  const onSubmit = async (v) => {
    try {
      const saved = await studentApi.updateAccount({ phone: v.phone.trim() })
      reset({ phone: saved.phone ?? '' })
      toast.success('Account phone saved')
      reload()
      refresh?.()
    } catch (err) {
      if (!applyFieldErrors(err, setError, ['phone'])) toast.error("Couldn't save", getErrorMessage(err))
    }
  }
  return (
    <div className="space-y-6 animate-fade-in">
      <PageHeader title="Account settings" description="Your Classora sign-in account. Your role, username, email and the student record it belongs to are managed by the school." />
      <div className="grid gap-6 lg:grid-cols-2">
        <div className="space-y-6">
          <Card data-testid="account-info">
            <CardHeader title="Account" />
            <dl className="grid grid-cols-2 gap-px bg-slate-100">
              {[['Name', account.full_name], ['Username', `@${account.username}`], ['Email', account.email], ['Status', <StatusBadge key="s" status={account.status} />],
                ['Student record', `${account.student.full_name} · ${account.student.admission_number}`], ['Last sign-in', formatRelative(account.last_login_at)],
                ['Password changed', formatDate(account.password_changed_at)], ['Member since', formatDate(account.created_at)]].map(([k, v]) => (
                <div key={k} className="min-w-0 bg-white px-5 py-3"><dt className="text-xs text-slate-500">{k}</dt><dd className="mt-0.5 truncate text-sm font-medium text-slate-900">{v}</dd></div>
              ))}
            </dl>
          </Card>
          <Card>
            <CardHeader title="Account phone" description="Used by the school to reach you about your account." />
            <form onSubmit={handleSubmit(onSubmit)} noValidate data-testid="account-form">
              <div className="p-5 sm:p-6"><Input label="Phone" icon={Phone} autoComplete="tel" error={errors.phone?.message} {...register('phone', rules.phone)} /></div>
              <div className="flex justify-end border-t border-slate-100 px-5 py-4 sm:px-6"><Button type="submit" icon={Save} loading={isSubmitting} disabled={!isDirty}>Save</Button></div>
            </form>
          </Card>
        </div>
        <div id="password"><ChangePasswordCard user={user} /></div>
      </div>
    </div>
  )
}
