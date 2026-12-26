import { useEffect, useMemo, useState } from 'react'
import { Link, useNavigate, useParams } from '@tanstack/react-router'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { ChevronLeft, Trash2, X } from 'lucide-react'
import { adminClubsApi } from '../api/adminClubs'
import type { Club } from '../api/clubs'
import { formatDate, useRegionalPrefs } from '../utils/date'
import { UserAvatar } from '../components/UserAvatar'
import { ConfirmDialog } from '../components/ConfirmDialog'

const inputCls = 'w-full bg-surface border border-subtle rounded px-3 py-2.5 text-sm text-primary placeholder-muted focus:outline-none focus:border-[var(--brass)]/50 transition-colors'
const labelCls = 't-section-title'
const btnPrimary = 'btn-brass disabled:opacity-50 disabled:cursor-not-allowed text-inverse font-medium text-[11px] tracking-widest uppercase py-2.5 px-4 rounded transition-all'
const sectionCls = 'border border-subtle bg-surface rounded-lg p-4 lg:p-5 space-y-4'

function parseError(error: unknown) {
  if (!(error instanceof Error)) return 'Request failed.'
  const msg = error.message
  const match = msg.match(/\{.*\}$/)
  if (!match) return msg
  try {
    const parsed = JSON.parse(match[0]) as { error?: string }
    return parsed.error ?? msg
  } catch {
    return msg
  }
}

function ConfirmDeleteModal({ club, onConfirm, onCancel, isPending }: {
  club: Club
  onConfirm: () => void
  onCancel: () => void
  isPending: boolean
}) {
  return (
    <div className="fixed inset-0 z-[110] flex items-end sm:items-center justify-center">
      <div className="absolute inset-0 bg-[var(--overlay-bg)] backdrop-blur-sm" onClick={onCancel} />
      <div className="relative w-full sm:max-w-sm bg-card border border-subtle rounded-t-2xl sm:rounded-2xl p-6 space-y-4">
        <div className="flex items-center justify-between">
          <h2 className="t-section-title">Delete Club</h2>
          <button onClick={onCancel} aria-label="Close" className="text-muted hover:text-secondary transition-colors">
            <X size={18} />
          </button>
        </div>
        <p className="text-sm text-secondary">
          Permanently delete <strong className="text-primary">{club.name}</strong>? This cannot be undone.
        </p>
        <div className="flex gap-3 justify-end">
          <button onClick={onCancel} className="border border-subtle hover:border-strong text-secondary hover:text-primary text-[11px] tracking-widest uppercase py-2.5 px-4 rounded transition-colors">
            Cancel
          </button>
          <button onClick={onConfirm} disabled={isPending} className="bg-[var(--error-text)] hover:opacity-90 disabled:opacity-50 disabled:cursor-not-allowed text-white font-medium text-[11px] tracking-widest uppercase py-2.5 px-4 rounded transition-opacity">
            {isPending ? 'Deleting…' : 'Delete'}
          </button>
        </div>
      </div>
    </div>
  )
}

export default function AdminClubDetail() {
  const { id } = useParams({ from: '/app/admin/clubs/$id' })
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const prefs = useRegionalPrefs()

  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [savedSnapshot, setSavedSnapshot] = useState('')
  const [saveOk, setSaveOk] = useState<string | null>(null)
  const [saveErr, setSaveErr] = useState<string | null>(null)
  const [showDeleteModal, setShowDeleteModal] = useState(false)
  const [removeTarget, setRemoveTarget] = useState<{ id: string; name: string } | null>(null)

  const { data: club, isLoading, error } = useQuery({
    queryKey: ['admin-club', id],
    queryFn: () => adminClubsApi.get(id),
  })

  useEffect(() => {
    if (!club) return
    const n = club.name
    const d = club.description ?? ''
    setName(n)
    setDescription(d)
    setSavedSnapshot(JSON.stringify({ name: n, description: d }))
  }, [club])

  const { data: membersData } = useQuery({
    queryKey: ['admin-club-members', id],
    queryFn: () => adminClubsApi.listMembers(id),
  })

  const members = membersData?.items ?? []

  const isDirty = useMemo(
    () => JSON.stringify({ name, description }) !== savedSnapshot,
    [name, description, savedSnapshot],
  )

  const saveMutation = useMutation({
    mutationFn: () => adminClubsApi.update(id, {
      name: name.trim() || undefined,
      description: description.trim() || undefined,
    }),
    onSuccess: (updated) => {
      queryClient.setQueryData(['admin-club', id], updated)
      queryClient.invalidateQueries({ queryKey: ['admin-clubs'] })
      const n = updated.name
      const d = updated.description ?? ''
      setName(n)
      setDescription(d)
      setSavedSnapshot(JSON.stringify({ name: n, description: d }))
      setSaveOk('Saved')
      setTimeout(() => setSaveOk(null), 2500)
    },
    onError: (err) => {
      setSaveErr(parseError(err))
      setTimeout(() => setSaveErr(null), 2500)
    },
  })

  const removeMemberMutation = useMutation({
    mutationFn: (userId: string) => adminClubsApi.removeMember(id, userId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['admin-club-members', id] })
    },
    onSettled: () => setRemoveTarget(null),
  })

  const deleteMutation = useMutation({
    mutationFn: () => adminClubsApi.delete(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['admin-clubs'] })
      navigate({ to: '/admin/clubs' })
    },
    onError: (err) => {
      setShowDeleteModal(false)
      setSaveErr(parseError(err))
      setTimeout(() => setSaveErr(null), 2500)
    },
  })

  useEffect(() => {
    if (!isDirty) return
    const handler = (e: BeforeUnloadEvent) => { e.preventDefault(); e.returnValue = '' }
    window.addEventListener('beforeunload', handler)
    return () => window.removeEventListener('beforeunload', handler)
  }, [isDirty])

  if (isLoading) {
    return (
      <div className="max-w-2xl mx-auto px-4 lg:px-6 py-6 lg:py-8 space-y-4">
        <div className="h-6 w-32 rounded skeleton" />
        <div className="h-40 rounded skeleton" />
      </div>
    )
  }

  if (error || !club) {
    return (
      <div className="max-w-2xl mx-auto px-4 lg:px-6 py-6 lg:py-8">
        <p className="text-[var(--error-text)] text-sm">{error ? parseError(error) : 'Club not found.'}</p>
      </div>
    )
  }

  return (
    <div className="max-w-2xl mx-auto px-4 lg:px-6 py-6 lg:py-8 space-y-6">
      <Link
        to="/admin/clubs"
        className="flex items-center gap-1 t-section-title hover:text-secondary transition-colors"
      >
        <ChevronLeft size={14} />
        All Clubs
      </Link>

      <div>
        <h1 className="t-page-title">{club.name}</h1>
        <p className="text-xs text-muted mt-0.5">{club.member_count} members</p>
      </div>

      {/* Edit form */}
      <div className={sectionCls}>
        <h2 className="t-section-title">Settings</h2>
        <div className="space-y-3">
          <div className="space-y-1.5">
            <label htmlFor="admin-club-detail-name" className={labelCls}>Name</label>
            <input
              id="admin-club-detail-name"
              type="text"
              value={name}
              onChange={e => setName(e.target.value)}
              className={inputCls}
            />
          </div>
          <div className="space-y-1.5">
            <label htmlFor="admin-club-detail-description" className={labelCls}>Description</label>
            <textarea
              id="admin-club-detail-description"
              value={description}
              onChange={e => setDescription(e.target.value)}
              rows={2}
              className={`${inputCls} resize-none`}
            />
          </div>
        </div>
        <div className="flex items-center gap-3">
          <button
            onClick={() => saveMutation.mutate()}
            disabled={saveMutation.isPending || !isDirty}
            className={btnPrimary}
          >
            {saveMutation.isPending ? 'Saving…' : 'Save Changes'}
          </button>
          {saveOk && <span className="text-xs text-[var(--success-text)]">{saveOk}</span>}
          {saveErr && <span className="text-xs text-[var(--error-text)]">{saveErr}</span>}
        </div>
      </div>

      {/* Members */}
      <div className={sectionCls}>
        <h2 className="t-section-title">Members ({members.length})</h2>
        {members.length === 0 ? (
          <p className="text-sm text-muted">No members.</p>
        ) : (
          <div className="divide-y divide-subtle">
            {members.map(m => (
              <div key={m.user_id} className="flex items-center justify-between py-2.5">
                <div className="flex items-center gap-2">
                  <UserAvatar
                    user={{ id: m.user_id, display_name: m.display_name, avatar_url: m.avatar_url }}
                    size={24}
                    variant="brass"
                    linkToProfile
                  />
                  <div>
                    <div className="flex items-center gap-1.5">
                      <span className="text-sm text-primary">{m.display_name}</span>
                      {m.is_admin && (
                        <span className="text-[9px] tracking-widest uppercase bg-[var(--brass)]/10 text-[var(--brass)] px-1.5 py-0.5 rounded">
                          Admin
                        </span>
                      )}
                    </div>
                    <span className="text-xs text-muted">Joined {formatDate(m.joined_at, prefs)}</span>
                  </div>
                </div>
                <button
                  onClick={() => setRemoveTarget({ id: m.user_id, name: m.display_name })}
                  disabled={removeMemberMutation.isPending}
                  className="text-muted hover:text-[var(--error-text)] transition-colors p-1"
                  title="Remove member"
                >
                  <Trash2 size={14} />
                </button>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* Danger zone */}
      <div className={`${sectionCls} border-[var(--error-border)]`}>
        <h2 className="t-section-title text-[var(--error-text)]">Danger Zone</h2>
        <div className="flex items-center justify-between">
          <div>
            <p className="text-sm text-secondary">Delete this club</p>
            <p className="text-xs text-muted">This action is permanent and cannot be undone.</p>
          </div>
          <button
            onClick={() => setShowDeleteModal(true)}
            className="border border-[var(--error-border)] text-[var(--error-text)] hover:bg-[var(--error-bg)] text-[11px] tracking-widest uppercase py-2.5 px-4 rounded transition-colors"
          >
            Delete Club
          </button>
        </div>
      </div>

      {showDeleteModal && (
        <ConfirmDeleteModal
          club={club}
          onConfirm={() => deleteMutation.mutate()}
          onCancel={() => setShowDeleteModal(false)}
          isPending={deleteMutation.isPending}
        />
      )}

      <ConfirmDialog
        open={removeTarget !== null}
        title={`Remove ${removeTarget?.name}?`}
        message="They will lose their membership and any moderator permissions in this club."
        confirmLabel="Remove"
        confirmDisabled={removeMemberMutation.isPending}
        onConfirm={() => removeTarget && removeMemberMutation.mutate(removeTarget.id)}
        onCancel={() => setRemoveTarget(null)}
      />
    </div>
  )
}
