import { useState, useEffect, useRef } from 'react'
import { useNavigate, useSearch, Link } from '@tanstack/react-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Camera, Upload, X, Trophy, HelpCircle, Trash2, ChevronLeft } from 'lucide-react'
import { scoreCardApi } from '../api/scoreCards'
import { ApiError } from '../api/client'
import { toast } from '../store/toast'
import { useAuthStore } from '../store/auth'
import { gearApi } from '../api/gear'
import { leagueApi } from '../api/leagues'
import { ConfirmDialog } from '../components/ConfirmDialog'
import { ImageEditor } from '../components/ImageEditor'
import { type LocationValue } from '../components/LocationField'
import { PlaceSelector } from '../components/PlaceSelector'
import { CardContextPicker } from '../components/CardContextPicker'
import { contextChangePlan, type CardContext } from '../utils/cardContext'
import { useSmartBack } from '../hooks/useSmartBack'
import { captureImageOrClick } from '../utils/imagePicker'

const today = () => new Date().toISOString().slice(0, 10)

type Shot = { score: number; x: boolean }

export default function ScoreEntry() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const smartBack = useSmartBack('/scores')
  const search = useSearch({ strict: false }) as { leagueId?: string; roundId?: string; draftId?: string; eventSlug?: string }
  const leagueId = search.leagueId
  const roundIdParam = search.roundId
  const draftId = search.draftId
  const eventSlug = search.eventSlug

  const [shots, setShots] = useState<Shot[]>(
    Array.from({ length: 25 }, () => ({ score: 0, x: false }))
  )
  const [selectedShot, setSelectedShot] = useState<number | null>(null)
  const [shotAt, setShotAt] = useState(today())
  const [location, setLocation] = useState<LocationValue>({ label: '' })
  const [locationId, setLocationId] = useState<string | null>(null)
  const [windMph, setWindMph] = useState('')
  const [tempCelsius, setTempCelsius] = useState('')
  const [notes, setNotes] = useState('')
  const [rifleId, setRifleId] = useState<string>('')
  const [pelletId, setPelletId] = useState<string>('')
  const userDefaultVis = useAuthStore((s) => s.user?.default_score_visibility ?? 'public') as 'public' | 'followers' | 'private'
  const [visibility, setVisibility] = useState<'public' | 'followers' | 'private'>(userDefaultVis)
  const [imageFile, setImageFile] = useState<File | null>(null)
  const [imagePreview, setImagePreview] = useState<string | null>(null)
  const [editingFile, setEditingFile] = useState<File | null>(null)
  const [showHelp, setShowHelp] = useState(() => {
    try { return !localStorage.getItem('sub12-score-help-seen') } catch { /* localStorage unavailable */ return true }
  })
  const [confirmDeleteDraft, setConfirmDeleteDraft] = useState(false)
  // The card's context. Seeded from the search params (or the draft being
  // refined) and changeable from here — a card captured against the wrong
  // league, or one whose round filled up, must be movable without re-shooting.
  const [cardContext, setCardContext] = useState<CardContext>(search.leagueId ? 'league' : 'personal')
  const [ctxLeagueId, setCtxLeagueId] = useState<string | null>(search.leagueId ?? null)
  const [ctxClubId, setCtxClubId] = useState<string | null>(null)
  // Once the user picks a context themselves, a late-arriving draft fetch must
  // not overwrite it.
  const [contextTouched, setContextTouched] = useState(false)
  const [roundRefusal, setRoundRefusal] = useState('')
  const fileInputRef = useRef<HTMLInputElement>(null)
  const cameraInputRef = useRef<HTMLInputElement>(null)

  const { data: rifleData } = useQuery({ queryKey: ['rifles'], queryFn: () => gearApi.listRifles() })
  const { data: pelletData } = useQuery({ queryKey: ['pellets'], queryFn: () => gearApi.listPellets() })
  const rifles = rifleData?.items ?? []
  const pellets = pelletData?.items ?? []

  // Refine flow: hydrate form fields from a quick-capture draft. On submit,
  // the mutation PATCHes the draft (including the 25-shot grid) and calls
  // graduate to flip is_draft=false.
  const { data: draft } = useQuery({
    queryKey: ['score-card', draftId],
    queryFn: () => scoreCardApi.get(draftId!),
    enabled: !!draftId,
  })
  useEffect(() => {
    if (!draft) return
    setShotAt(draft.shot_at)
    if (draft.location || draft.location_lat != null || draft.location_lng != null) {
      setLocation({
        label: draft.location ?? '',
        lat: draft.location_lat ?? undefined,
        lng: draft.location_lng ?? undefined,
      })
    }
    if (draft.wind_mph != null) setWindMph(String(draft.wind_mph))
    if (draft.temp_celsius != null) setTempCelsius(String(draft.temp_celsius))
    if (draft.notes) setNotes(draft.notes)
    if (draft.rifle_id) setRifleId(draft.rifle_id)
    if (draft.pellet_id) setPelletId(draft.pellet_id)
    if (draft.location_id) setLocationId(draft.location_id)
    if (draft.visibility === 'public' || draft.visibility === 'followers' || draft.visibility === 'private') {
      setVisibility(draft.visibility)
    }
    if (draft.card_image_url && !imagePreview) {
      setImagePreview(draft.card_image_url)
    }
    if (!contextTouched) {
      if (draft.league_round_id) {
        setCardContext('league')
      } else if (draft.club_id) {
        setCardContext('club')
        setCtxClubId(draft.club_id)
      }
    }
    // Shot grid stays empty on a quick-capture draft — the user fills it
    // here during refinement, which is the whole point.
  }, [draft, imagePreview, contextTouched])

  // A draft opened from Drafts carries its league in the search params, but a
  // draft reached any other way only carries the round — resolve the league so
  // the picker can show which one it is.
  const { data: draftLeague } = useQuery({
    queryKey: ['score-cards', draftId, 'league'],
    queryFn: () => leagueApi.getLeagueForScoreCard(draftId!),
    enabled: !!draftId && !!draft?.league_round_id && !leagueId,
  })
  useEffect(() => {
    if (draftLeague?.id && !ctxLeagueId) setCtxLeagueId(draftLeague.id)
  }, [draftLeague, ctxLeagueId])

  // League context
  const { data: league } = useQuery({
    queryKey: ['leagues', ctxLeagueId],
    queryFn: () => leagueApi.get(ctxLeagueId!),
    enabled: !!ctxLeagueId,
  })

  // Ensure a default round exists for score submission
  const { data: ensuredRound } = useQuery({
    queryKey: ['leagues', ctxLeagueId, 'ensure-round'],
    queryFn: () => leagueApi.ensureDefaultRound(ctxLeagueId!),
    enabled: !!ctxLeagueId && cardContext === 'league',
  })

  // League config for require_image_upload and max_submissions_per_round
  const { data: leagueConfig } = useQuery({
    queryKey: ['leagues', ctxLeagueId, 'config'],
    queryFn: () => leagueApi.getConfig(ctxLeagueId!),
    enabled: !!ctxLeagueId,
  })

  // The round the current selection lands in. While the card's original league
  // is still the chosen one it keeps its own round; picking a different league
  // means the round that league resolves to instead.
  const originalLeagueId = leagueId ?? draftLeague?.id ?? null
  const keepsOriginalRound = !!ctxLeagueId && ctxLeagueId === originalLeagueId
  const leagueRoundId = cardContext === 'league'
    ? (keepsOriginalRound
      ? (roundIdParam ?? draft?.league_round_id ?? ensuredRound?.round_id)
      : ensuredRound?.round_id)
    : undefined
  const asLeague = cardContext === 'league' && !!leagueRoundId
  const requireImage = asLeague && leagueConfig?.require_image_upload
  // Picking League or Club without naming one would quietly save a personal
  // card, so the save waits for the answer.
  const contextIncomplete =
    (cardContext === 'league' && !ctxLeagueId) || (cardContext === 'club' && !ctxClubId)
  // Until the draft has landed we don't know what context it is in, so a save
  // would compare against nothing and could re-submit a card to the round it
  // is already in.
  const draftLoading = !!draftId && !draft
  // An image already on the draft satisfies require_image_upload — the refine
  // flow would otherwise demand the photo be picked again to submit.
  const hasImage = !!imageFile || !!draft?.card_image_url

  // How many cards this round has already taken from the user. The cap is
  // enforced server-side at graduation; counting here is what lets the form
  // say so before the user fills in 25 shots and gets refused.
  const { data: leagueCards } = useQuery({
    queryKey: ['score-cards', 'league', ctxLeagueId],
    queryFn: () => scoreCardApi.list(100, 0, 'league', ctxLeagueId!),
    enabled: !!ctxLeagueId && !!leagueRoundId,
  })
  const maxSubmissions = leagueConfig?.max_submissions_per_round ?? 0
  const usedSubmissions = (leagueCards?.items ?? []).filter(
    (c) => c.league_round_id === leagueRoundId && c.id !== draftId,
  ).length
  const roundFull = roundRefusal !== '' || (maxSubmissions > 0 && usedSubmissions >= maxSubmissions)

  const shotScores = shots.map(s => s.score)
  const shotXs = shots.map(s => s.x)
  const totalScore = shots.reduce((a, s) => a + s.score, 0)
  const xCount = shots.filter(s => s.x).length
  const avg = totalScore / 25
  const enteredCount = shots.filter(s => s.score > 0).length
  const xRingCount = xCount
  const innerCount = shots.filter((s, i) => s.score >= 9 && !(s.score === 10 && shotXs[i])).length
  const outerCount = shots.filter(s => s.score > 0 && s.score < 9).length

  const dateParts = shotAt.split('-')
  const prettyDate = dateParts.length === 3 && dateParts[0].length === 4
    ? `${dateParts[2]}/${dateParts[1]}/${dateParts[0]}`
    : shotAt

  function setScore(i: number, score: number, x: boolean) {
    setShots(prev => {
      const next = [...prev]
      next[i] = { score, x }
      return next
    })
  }

  // Cycle: 0 → 1 → 2 → … → 10 → X → 0
  function cycleScore(i: number) {
    setShots(prev => {
      const next = [...prev]
      const { score, x } = prev[i]
      if (score === 10 && !x) {
        next[i] = { score: 10, x: true }
      } else if (score === 10 && x) {
        next[i] = { score: 0, x: false }
      } else {
        next[i] = { score: score + 1, x: false }
      }
      return next
    })
  }

  function handleCellClick(i: number) {
    if (selectedShot === i) {
      cycleScore(i)
    } else {
      setSelectedShot(i)
    }
  }

  function handleScoreButton(val: number | 'X') {
    if (selectedShot === null) return
    if (val === 'X') {
      setScore(selectedShot, 10, true)
    } else {
      setScore(selectedShot, val, false)
    }
    if (selectedShot < 24) {
      setSelectedShot(selectedShot + 1)
    }
  }

  function handleImageSelect(file: File | undefined) {
    if (!file) return
    setEditingFile(file)
  }

  function onEdited(file: File) {
    if (file.size > 10 * 1024 * 1024) {
      toast('Image must be under 10 MB', 'error')
      return
    }
    if (imagePreview) URL.revokeObjectURL(imagePreview)
    setImageFile(file)
    setImagePreview(URL.createObjectURL(file))
    setEditingFile(null)
  }

  function clearImage() {
    setImageFile(null)
    if (imagePreview) {
      URL.revokeObjectURL(imagePreview)
      setImagePreview(null)
    }
  }

  function startEditExisting() {
    if (imageFile) setEditingFile(imageFile)
  }

  // Keyboard navigation and direct input
  const selectedRef = useRef(selectedShot)
  selectedRef.current = selectedShot

  useEffect(() => {
    function handleKeyDown(e: KeyboardEvent) {
      const sel = selectedRef.current
      if (sel === null) return
      if (
        e.target instanceof HTMLInputElement ||
        e.target instanceof HTMLTextAreaElement ||
        e.target instanceof HTMLSelectElement
      ) return

      const key = e.key

      if (key === 'x' || key === 'X') {
        e.preventDefault()
        setScore(sel, 10, true)
        if (sel < 24) setSelectedShot(sel + 1)
      } else if (key >= '0' && key <= '9') {
        e.preventDefault()
        setScore(sel, parseInt(key), false)
        if (sel < 24) setSelectedShot(sel + 1)
      } else if (key === 'Backspace' || key === 'Delete') {
        e.preventDefault()
        setScore(sel, 0, false)
      } else if (key === 'ArrowRight') {
        e.preventDefault()
        if (sel < 24) setSelectedShot(sel + 1)
      } else if (key === 'ArrowLeft') {
        e.preventDefault()
        if (sel > 0) setSelectedShot(sel - 1)
      } else if (key === 'ArrowDown') {
        e.preventDefault()
        if (sel + 5 <= 24) setSelectedShot(sel + 5)
      } else if (key === 'ArrowUp') {
        e.preventDefault()
        if (sel - 5 >= 0) setSelectedShot(sel - 5)
      } else if (key === 'Escape') {
        e.preventDefault()
        setSelectedShot(null)
      } else if (key === 'Tab') {
        e.preventDefault()
        if (e.shiftKey) {
          if (sel > 0) setSelectedShot(sel - 1)
        } else {
          if (sel < 24) setSelectedShot(sel + 1)
        }
      }
    }

    window.addEventListener('keydown', handleKeyDown)
    return () => window.removeEventListener('keydown', handleKeyDown)
  }, [])

  // How the card gets from where it is to the context the user has picked:
  // leaving a league is a PATCH detach, joining or changing one is a
  // submit-to-league call, and the club link rides along on the PATCH.
  const changePlan = contextChangePlan({
    target: cardContext,
    targetRoundId: leagueRoundId,
    targetClubId: ctxClubId,
    currentRoundId: draft?.league_round_id,
    currentClubId: draft?.club_id,
  })

  function buildPayload(forDraft: boolean) {
    const base = {
      shot_at: shotAt,
      shot_scores: shotScores,
      shot_xs: shotXs,
      location: location.label || undefined,
      location_lat: location.lat,
      location_lng: location.lng,
      wind_mph: windMph ? Number(windMph) : undefined,
      temp_celsius: tempCelsius ? Number(tempCelsius) : undefined,
      notes: notes || undefined,
      rifle_id: rifleId || undefined,
      pellet_id: pelletId || undefined,
      visibility,
      location_id: locationId ?? undefined,
    }
    if (forDraft) {
      // PATCH semantics: omit to keep, empty string to clear.
      return { ...base, ...changePlan.patch }
    }
    // A brand-new card carries its context on the INSERT instead.
    return {
      ...base,
      league_round_id: asLeague ? leagueRoundId : undefined,
      club_id: cardContext === 'club' ? ctxClubId ?? undefined : undefined,
    }
  }

  const mutation = useMutation({
    mutationFn: async () => {
      const payload = buildPayload(!!draftId)

      let card
      let imageFailedReason: string | null = null

      if (draftId) {
        // Refine flow: PATCH the existing draft with the full shot grid,
        // upload any newly picked photo, then graduate. Graduate re-runs
        // verification logic and league limit enforcement.
        await scoreCardApi.update(draftId, payload)
        if (changePlan.submitRoundId) {
          await scoreCardApi.submitToLeague(draftId, changePlan.submitRoundId)
        }
        if (imageFile) {
          try {
            await scoreCardApi.uploadImage(draftId, imageFile)
          } catch (err) {
            imageFailedReason = err instanceof Error && err.message ? err.message : 'unknown error'
          }
        }
        card = await scoreCardApi.graduate(draftId)
      } else {
        card = await scoreCardApi.create(payload)
        if (imageFile) {
          try {
            await scoreCardApi.uploadImage(card.id, imageFile)
          } catch (err) {
            imageFailedReason = err instanceof Error && err.message ? err.message : 'unknown error'
          }
        }
      }
      return { card, imageFailedReason, wasDraft: !!draftId }
    },
    onSuccess: ({ card, imageFailedReason, wasDraft }) => {
      qc.invalidateQueries({ queryKey: ['score-drafts'] })
      qc.invalidateQueries({ queryKey: ['score-drafts-count'] })
      qc.invalidateQueries({ queryKey: ['event-cards'] })
      // The global staleTime is 5 minutes, so without this the Dashboard,
      // Profile, and ScoreHistory 'score-cards' lists (and the Dashboard's
      // 'stats' summary) would keep showing pre-save data until it lapses.
      qc.invalidateQueries({ queryKey: ['score-cards'] })
      qc.invalidateQueries({ queryKey: ['stats'] })
      if (imageFailedReason) {
        toast(`Score card saved, but image upload failed: ${imageFailedReason}. Try again from the card.`, 'error')
      } else {
        toast(
          wasDraft
            ? (asLeague ? 'Draft refined and submitted' : 'Draft refined and saved')
            : 'Score card saved',
          'success',
        )
      }
      if (eventSlug) {
        navigate({ to: '/events/$slug', params: { slug: eventSlug } })
      } else {
        navigate({ to: '/scores/$id', params: { id: card.id } })
      }
    },
    onError: (err: unknown) => {
      // 409 means the round took no card: it is full, or not open. On the refine flow the PATCH has
      // already landed, so the work isn't lost — the card stays a draft and
      // the user picks between a later round and a personal card.
      if (err instanceof ApiError && err.status === 409) {
        const reason = err.message.charAt(0).toUpperCase() + err.message.slice(1)
        setRoundRefusal(reason)
        setCardContext('personal')
        setContextTouched(true)
        toast(
          draftId
            ? `${reason} — your card is still saved as a draft. Save it as a personal card, or submit it to another round later.`
            : `${reason} — save this card as a personal card instead, or submit it to another round later.`,
          'error',
        )
        return
      }
      const msg = err instanceof Error ? err.message : 'Failed to save score card'
      toast(msg, 'error')
    },
  })

  // Refining without graduating: the shot grid and metadata are saved, the
  // card stays in Drafts. The way to keep working on a card that has nowhere
  // to go yet — a full round, or a round that hasn't opened.
  const saveDraftMutation = useMutation({
    mutationFn: async () => {
      await scoreCardApi.update(draftId!, buildPayload(true))
      if (changePlan.submitRoundId) {
        await scoreCardApi.submitToLeague(draftId!, changePlan.submitRoundId)
      }
      if (imageFile) {
        await scoreCardApi.uploadImage(draftId!, imageFile)
      }
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['score-drafts'] })
      qc.invalidateQueries({ queryKey: ['score-drafts-count'] })
      qc.invalidateQueries({ queryKey: ['score-card', draftId] })
      toast('Draft saved', 'success')
      navigate({ to: '/drafts' })
    },
    onError: (err) => {
      toast(err instanceof Error ? err.message : 'Failed to save draft', 'error')
    },
  })

  const deleteDraftMutation = useMutation({
    mutationFn: () => scoreCardApi.remove(draftId!),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['score-drafts'] })
      qc.invalidateQueries({ queryKey: ['score-drafts-count'] })
      toast('Draft deleted', 'success')
      navigate({ to: '/drafts' })
    },
    onError: (err) => {
      toast(err instanceof Error ? err.message : 'Failed to delete draft', 'error')
    },
  })

  const inputCls =
    'w-full bg-surface border border-subtle rounded px-3 py-2 text-primary text-sm focus:outline-none focus:border-[var(--brass)]/50'
  const sidebarLabelCls = 't-section-title'

  function cellLabel(i: number): string {
    const { score, x } = shots[i]
    if (score === 0) return String(i + 1)
    if (score === 10 && x) return 'X'
    return String(score)
  }

  return (
    <div className="p-4 lg:p-8 space-y-5 lg:space-y-6 max-w-6xl mx-auto pb-24">
      {/* Top action bar */}
      <div className="flex items-center justify-between gap-3">
        <button
          type="button"
          onClick={smartBack}
          aria-label="Back"
          className="flex items-center gap-1.5 t-section-title hover:text-secondary transition-colors"
        >
          <ChevronLeft size={16} /> Back
        </button>
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={() => setShowHelp(true)}
            className="flex items-center gap-1.5 t-section-title hover:text-[var(--brass)] border border-subtle hover:border-[var(--brass)]/40 rounded px-3 py-1.5 transition-colors"
            aria-label="How to enter scores"
          >
            <HelpCircle size={13} /> Help
          </button>
          {draftId && (
            <button
              type="button"
              onClick={() => setConfirmDeleteDraft(true)}
              disabled={deleteDraftMutation.isPending || mutation.isPending}
              className="flex items-center gap-1.5 t-section-title hover:text-[var(--error-text)] border border-subtle hover:border-[var(--error-text)]/40 rounded px-3 py-1.5 transition-colors disabled:opacity-50 disabled:cursor-not-allowed"
              aria-label="Delete draft"
            >
              <Trash2 size={13} /> Delete
            </button>
          )}
        </div>
      </div>

      {/* Context — personal, league or club, changeable right up to saving */}
      <div className="rounded-lg border border-subtle bg-surface px-4 py-3 space-y-2.5">
        <div className="flex items-center gap-2">
          <Trophy size={14} className="text-[var(--brass)]" />
          <span className="text-[11px] tracking-widest uppercase text-muted font-medium">Context</span>
          {asLeague && league && (
            <>
              <span className="t-section-title">·</span>
              <span className="text-xs text-secondary">{league.name}</span>
            </>
          )}
          {/* Which round this lands in is not obvious once a league runs a
              schedule, and it decides which submission cap applies. */}
          {asLeague && ensuredRound && (
            <span className="ml-auto text-[10px] tracking-widest uppercase text-muted truncate">
              {ensuredRound.season_name} · {ensuredRound.round_name}
            </span>
          )}
        </div>
        <CardContextPicker
          context={cardContext}
          onContextChange={(c) => {
            setContextTouched(true)
            setCardContext(c)
            setRoundRefusal('')
          }}
          leagueId={ctxLeagueId}
          onLeagueChange={(id) => {
            setContextTouched(true)
            setCtxLeagueId(id)
            setRoundRefusal('')
          }}
          clubId={ctxClubId}
          onClubChange={(id) => {
            setContextTouched(true)
            setCtxClubId(id)
          }}
          selectClassName={inputCls}
        />
        {roundFull && (
          <p className="text-xs text-secondary">
            {maxSubmissions > 0 && !roundRefusal
              ? `This round is full — it takes ${maxSubmissions} card${maxSubmissions === 1 ? '' : 's'} per shooter and you've submitted ${usedSubmissions}. `
              : `${roundRefusal}. `}
            {cardContext === 'league'
              ? draftId
                ? 'Switch it to Personal, or keep working on it as a draft and submit it to another round later.'
                : 'Switch it to Personal, or submit it to another round later.'
              : 'This card will be saved as a personal card.'}
          </p>
        )}
      </div>
      {requireImage && !hasImage && (
        <div className="flex items-center gap-2 rounded-lg border border-amber-500/30 bg-amber-500/5 px-4 py-2.5">
          <span className="text-[11px] tracking-widest uppercase text-amber-700 dark:text-amber-400 font-medium">Photo required</span>
          <span className="t-section-title">·</span>
          <span className="text-xs text-secondary">This league requires a score card photo before you can submit</span>
        </div>
      )}

      {/* Hero */}
      <div className="rounded-lg border border-subtle bg-surface px-5 py-5 lg:px-6 lg:py-6">
        <div className="flex flex-col lg:flex-row lg:items-start lg:justify-between gap-5">
          <div className="space-y-3 min-w-0">
            <div className="flex items-baseline gap-3 font-mono">
              <h1 className="t-page-title">{prettyDate}</h1>
              <span className="text-base text-muted uppercase tracking-widest">
                {draftId ? 'Refine' : 'New'}
              </span>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-[10px] tracking-widest uppercase px-2 py-0.5 rounded bg-surface-hover text-muted">
                {asLeague ? 'League' : cardContext === 'club' ? 'Club' : 'Personal'}
              </span>
              {league && asLeague && (
                <span className="text-[10px] tracking-widest uppercase text-[var(--brass)] bg-[var(--brass)]/10 px-2 py-0.5 rounded">
                  {league.name}
                </span>
              )}
              <span className="text-[10px] tracking-widest uppercase text-muted bg-surface-hover px-2 py-0.5 rounded">
                {enteredCount}/25
              </span>
            </div>
          </div>
          <div className="flex items-start gap-6 font-mono shrink-0">
            <div className="text-right">
              <p className="text-4xl lg:text-5xl font-semibold text-primary leading-none">{totalScore}</p>
              <p className="mt-2 text-[10px] tracking-widest uppercase text-muted">Running total</p>
            </div>
            <div className="grid grid-cols-2 gap-x-4 gap-y-1 text-right">
              <span className="text-[10px] tracking-widest uppercase text-muted">X</span>
              <span className="text-xl text-[var(--brass)] font-semibold">{xCount}</span>
              <span className="text-[10px] tracking-widest uppercase text-muted">Avg</span>
              <span className="text-xl text-secondary font-semibold">{avg.toFixed(1)}</span>
            </div>
          </div>
        </div>
      </div>

      {/* Main grid: shot input + sidebar */}
      <div className="lg:grid lg:grid-cols-3 lg:gap-5 space-y-5 lg:space-y-0">
        {/* Shot grid card */}
        <div className="lg:col-span-2 rounded-lg border border-subtle bg-surface p-5 space-y-4">
          <div className="flex items-center gap-2 border-b border-subtle pb-2">
            <span className="text-[11px] tracking-widest uppercase text-[var(--brass)] border-b-2 border-[var(--brass)] pb-1">Shot grid</span>
          </div>

          <div className="grid grid-cols-5 gap-2 lg:gap-3">
            {shots.map(({ score, x }, i) => {
              const isSelected = selectedShot === i
              const label = cellLabel(i)
              return (
                <button
                  key={i}
                  onClick={() => handleCellClick(i)}
                  aria-label={`Shot ${i + 1}: ${score === 0 ? 'not entered' : score === 10 && x ? 'X (inner ten)' : String(score)}`}
                  className={[
                    'relative aspect-square rounded font-mono font-semibold transition-all select-none flex items-center justify-center',
                    isSelected
                      ? 'border-2 border-[var(--brass)] ring-2 ring-[var(--brass)]/30 scale-[1.05] z-10'
                      : 'border border-subtle',
                    !isSelected && score === 0 && 'bg-surface text-muted',
                    !isSelected && score === 10 && x && 'bg-[var(--brass)]/15 border-[var(--brass)]/50 text-[var(--brass)]',
                    !isSelected && score === 10 && !x && 'bg-[var(--brass)]/10 border-[var(--brass)]/40 text-[var(--brass)]',
                    !isSelected && score > 0 && score < 10 && 'bg-surface-hover border-strong text-secondary',
                    isSelected && score === 0 && 'bg-[var(--brass)]/5 text-muted',
                    isSelected && score > 0 && score < 10 && 'bg-[var(--brass)]/10 text-primary',
                    isSelected && score === 10 && 'bg-[var(--brass)]/15 text-[var(--brass)]',
                  ].filter(Boolean).join(' ')}
                >
                  <span className={label === 'X' ? 'text-xl' : label === '10' ? 'text-base' : 'text-lg'}>
                    {label}
                  </span>
                </button>
              )
            })}
          </div>

          {/* Score input panel — visible when a cell is selected */}
          {selectedShot !== null && (
            <div className="space-y-3 border-t border-subtle pt-4">
              <div className="flex items-center justify-between">
                <span className="text-xs tracking-wide text-muted">
                  Shot {selectedShot + 1}
                </span>
                <button
                  onClick={() => setSelectedShot(null)}
                  className="text-xs tracking-wide text-muted hover:text-secondary transition-colors"
                >
                  Done
                </button>
              </div>
              <div className="grid grid-cols-6 gap-1.5">
                {([0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 'X'] as const).map((val) => {
                  const { score, x: xFlag } = shots[selectedShot]
                  const isActive =
                    val === 'X'
                      ? score === 10 && xFlag
                      : score === (val as number) && !(val === 10 && xFlag)
                  return (
                    <button
                      key={val}
                      onClick={() => handleScoreButton(val as number | 'X')}
                      className={[
                        'py-2.5 rounded font-mono text-sm font-semibold transition-colors',
                        isActive
                          ? val === 'X' || val === 10
                            ? 'bg-[var(--brass)] text-inverse'
                            : 'bg-surface-active text-primary'
                          : val === 'X'
                            ? 'bg-[var(--brass)]/10 text-[var(--brass)] hover:bg-[var(--brass)]/20'
                            : 'bg-surface-hover text-secondary hover:bg-surface-active',
                      ].join(' ')}
                    >
                      {val}
                    </button>
                  )
                })}
              </div>
              <p className="text-xs text-muted text-center hidden lg:block">
                Arrow keys to navigate · type 0-9 or X · Esc to deselect
              </p>
            </div>
          )}

          {/* Ring-legend footer */}
          <div className="flex flex-wrap gap-x-6 gap-y-2 text-xs text-muted border-t border-subtle pt-3">
            <span className="flex items-center gap-2">
              <span className="w-2.5 h-2.5 rounded-full bg-[var(--brass)]" />
              X-ring hit · <span className="font-mono text-secondary ml-1">{xRingCount}</span>
            </span>
            <span className="flex items-center gap-2">
              <span className="w-2.5 h-2.5 rounded-full bg-[var(--brass)]/50" />
              10–9 ring · <span className="font-mono text-secondary ml-1">{innerCount}</span>
            </span>
            <span className="flex items-center gap-2">
              <span className="w-2.5 h-2.5 rounded-full bg-strong" />
              8 and below · <span className="font-mono text-secondary ml-1">{outerCount}</span>
            </span>
          </div>
        </div>

        {/* Sidebar */}
        <div className="space-y-4">
          {/* Date */}
          <div className="rounded-lg border border-subtle bg-surface p-4 space-y-2.5">
            <p className={`${sidebarLabelCls} border-b border-subtle pb-2`}>Date</p>
            <input
              aria-label="Date"
              type="date"
              value={shotAt}
              onChange={e => setShotAt(e.target.value)}
              className={`${inputCls} font-mono`}
            />
          </div>

          {/* Equipment */}
          <div className="rounded-lg border border-subtle bg-surface p-4 space-y-2.5">
            <p className={`${sidebarLabelCls} border-b border-subtle pb-2`}>Equipment</p>
            <div className="space-y-1.5">
              <label htmlFor="score-rifle" className={sidebarLabelCls}>Rifle</label>
              {rifles.length > 0 ? (
                <select id="score-rifle" value={rifleId} onChange={e => setRifleId(e.target.value)} className={inputCls}>
                  <option value="">— none —</option>
                  {rifles.map(r => (
                    <option key={r.id} value={r.id}>{r.make} {r.model} ({r.calibre})</option>
                  ))}
                </select>
              ) : (
                <p className="text-xs text-muted py-1">No rifles yet — <Link to="/gear" className="text-[var(--brass)] hover:opacity-80">add one in Gear</Link></p>
              )}
            </div>
            <div className="space-y-1.5">
              <label htmlFor="score-pellet" className={sidebarLabelCls}>Pellet</label>
              {pellets.length > 0 ? (
                <select id="score-pellet" value={pelletId} onChange={e => setPelletId(e.target.value)} className={inputCls}>
                  <option value="">— none —</option>
                  {pellets.map(p => (
                    <option key={p.id} value={p.id}>{p.brand} {p.model}{p.head_size_mm ? ` ${p.head_size_mm}mm` : ''}</option>
                  ))}
                </select>
              ) : (
                <p className="text-xs text-muted py-1">No pellets yet — <Link to="/gear" className="text-[var(--brass)] hover:opacity-80">add one in Gear</Link></p>
              )}
            </div>
          </div>

          {/* Conditions */}
          <div className="rounded-lg border border-subtle bg-surface p-4 space-y-2.5">
            <p className={`${sidebarLabelCls} border-b border-subtle pb-2`}>Conditions</p>
            <div className="space-y-1.5">
              <label className={sidebarLabelCls}>Location</label>
              <PlaceSelector
                locationId={locationId}
                onLocationIdChange={setLocationId}
                location={location}
                onLocationChange={setLocation}
                inputClassName={`${inputCls} placeholder:text-muted`}
              />
            </div>
            <div className="grid grid-cols-2 gap-3">
              <div className="space-y-1.5">
                <label htmlFor="score-wind" className={sidebarLabelCls}>Wind (mph)</label>
                <input
                  id="score-wind"
                  type="number"
                  step="0.1"
                  min="0"
                  value={windMph}
                  onChange={e => setWindMph(e.target.value)}
                  placeholder="e.g. 5"
                  className={`${inputCls} placeholder:text-muted font-mono`}
                />
              </div>
              <div className="space-y-1.5">
                <label htmlFor="score-temp" className={sidebarLabelCls}>Temp (°C)</label>
                <input
                  id="score-temp"
                  type="number"
                  step="0.1"
                  value={tempCelsius}
                  onChange={e => setTempCelsius(e.target.value)}
                  placeholder="e.g. 18"
                  className={`${inputCls} placeholder:text-muted font-mono`}
                />
              </div>
            </div>
          </div>

          {/* Notes */}
          <div className="rounded-lg border border-subtle bg-surface p-4 space-y-2.5">
            <p className={`${sidebarLabelCls} border-b border-subtle pb-2`}>Notes</p>
            <textarea
              aria-label="Notes"
              value={notes}
              onChange={e => setNotes(e.target.value)}
              rows={3}
              placeholder="Conditions, observations…"
              className={`${inputCls} placeholder:text-muted resize-none`}
            />
          </div>

          {/* Visibility */}
          <div className="rounded-lg border border-subtle bg-surface p-4 space-y-2.5">
            <p className={`${sidebarLabelCls} border-b border-subtle pb-2`}>Visibility</p>
            <div className="flex gap-2">
              {(['public', 'followers', 'private'] as const).map((v) => (
                <button
                  key={v}
                  type="button"
                  onClick={() => setVisibility(v)}
                  className={`flex-1 px-3 py-1.5 rounded border text-[11px] tracking-widest uppercase transition-colors ${
                    visibility === v
                      ? 'border-[var(--brass)] bg-[var(--brass)] text-inverse'
                      : 'border-subtle text-muted hover:text-secondary'
                  }`}
                >
                  {v === 'followers' ? 'Followers' : v.charAt(0).toUpperCase() + v.slice(1)}
                </button>
              ))}
            </div>
          </div>

          {/* Score Card Photo */}
          <div className="rounded-lg border border-subtle bg-surface p-4 space-y-2.5">
            <p className={`${sidebarLabelCls} border-b border-subtle pb-2`}>Score Card Photo</p>
            <input
              ref={fileInputRef}
              type="file"
              accept="image/*"
              className="hidden"
              onChange={(e) => handleImageSelect(e.target.files?.[0])}
            />
            <input
              ref={cameraInputRef}
              type="file"
              accept="image/*"
              capture="environment"
              className="hidden"
              onChange={(e) => handleImageSelect(e.target.files?.[0])}
            />
            {imagePreview ? (
              <div className="relative">
                <img src={imagePreview} alt="Score card preview" className="rounded border border-subtle max-h-48 w-full object-contain bg-surface" />
                <button
                  onClick={clearImage}
                  className="tap-target absolute top-2 right-2 bg-page/80 backdrop-blur rounded-full p-1 text-muted hover:text-primary transition-colors"
                  aria-label="Remove photo"
                >
                  <X size={16} />
                </button>
                {imageFile && (
                  <button
                    type="button"
                    onClick={startEditExisting}
                    className="absolute bottom-2 right-2 px-3 py-1 rounded-full bg-black/60 text-white text-[11px] tracking-wide"
                  >
                    Edit
                  </button>
                )}
              </div>
            ) : (
              <div className="flex gap-2">
                <button
                  type="button"
                  onClick={() => captureImageOrClick('photos', fileInputRef, handleImageSelect)}
                  className="flex-1 flex items-center justify-center gap-2 border border-dashed border-subtle rounded p-3 text-muted text-sm hover:border-[var(--brass)]/50 hover:text-secondary transition-colors"
                >
                  <Upload size={16} />
                  Upload
                </button>
                <button
                  type="button"
                  onClick={() => captureImageOrClick('camera', cameraInputRef, handleImageSelect)}
                  className="flex-1 flex items-center justify-center gap-2 border border-dashed border-subtle rounded p-3 text-muted text-sm hover:border-[var(--brass)]/50 hover:text-secondary transition-colors"
                >
                  <Camera size={16} />
                  Camera
                </button>
              </div>
            )}
          </div>
        </div>
      </div>

      {/* Submit */}
      <div className="space-y-2">
        <button
          onClick={() => mutation.mutate()}
          disabled={mutation.isPending || saveDraftMutation.isPending || deleteDraftMutation.isPending || !shotAt || draftLoading || contextIncomplete || (!!requireImage && !hasImage)}
          className="w-full py-3 rounded font-medium tracking-widest uppercase text-sm transition-colors disabled:opacity-50 disabled:cursor-not-allowed bg-[var(--brass)] text-inverse hover:opacity-90"
        >
          {mutation.isPending
            ? (asLeague ? 'Submitting…' : 'Saving…')
            : (asLeague ? 'Submit Score' : 'Save Card')}
        </button>
        {/* Refining doesn't have to finish the card: a draft can be saved and
            picked up again, which is the only option left when its round is
            full and the shooter wants to wait for the next one. */}
        {draftId && (
          <button
            type="button"
            onClick={() => saveDraftMutation.mutate()}
            disabled={mutation.isPending || saveDraftMutation.isPending || deleteDraftMutation.isPending || !shotAt || draftLoading || contextIncomplete}
            className="w-full py-2.5 rounded border border-subtle text-secondary font-medium tracking-widest uppercase text-sm transition-colors disabled:opacity-50 disabled:cursor-not-allowed hover:border-[var(--brass)]/40 hover:text-primary"
          >
            {saveDraftMutation.isPending ? 'Saving…' : 'Keep as draft'}
          </button>
        )}
        <p className="text-center text-xs text-muted tracking-wide">
          {contextIncomplete
            ? `Pick a ${cardContext} to continue, or switch back to Personal.`
            : selectedShot === null
              ? 'Tap a shot cell to select it, then use the buttons to set the score'
              : 'Use number buttons below, or arrow keys to navigate between shots'}
        </p>
      </div>

      {/* Help overlay */}
      {showHelp && (
        <div className="fixed inset-0 z-[110] flex items-center justify-center p-4">
          <div className="absolute inset-0 bg-black/50 backdrop-blur-sm" onClick={() => { setShowHelp(false); try { localStorage.setItem('sub12-score-help-seen', '1') } catch { /* localStorage unavailable */ } }} />
          <div className="relative bg-surface border border-subtle rounded-lg shadow-xl w-full max-w-sm p-5 space-y-4">
            <h3 className="t-subsection-title">How to enter scores</h3>
            <div className="space-y-3 text-sm text-secondary">
              <div className="flex items-start gap-3">
                <span className="shrink-0 w-6 h-6 rounded-full bg-[var(--brass)]/15 text-[var(--brass)] flex items-center justify-center text-xs font-semibold">1</span>
                <p><strong>Tap a cell</strong> in the 5x5 grid to select a shot position</p>
              </div>
              <div className="flex items-start gap-3">
                <span className="shrink-0 w-6 h-6 rounded-full bg-[var(--brass)]/15 text-[var(--brass)] flex items-center justify-center text-xs font-semibold">2</span>
                <p><strong>Set the score</strong> using the number buttons (0-10) that appear below the grid</p>
              </div>
              <div className="flex items-start gap-3">
                <span className="shrink-0 w-6 h-6 rounded-full bg-[var(--brass)]/15 text-[var(--brass)] flex items-center justify-center text-xs font-semibold">3</span>
                <p><strong>X means a perfect 10</strong> that also hit the centre dot (inner ten). Tap "X" for these</p>
              </div>
              <div className="flex items-start gap-3">
                <span className="shrink-0 w-6 h-6 rounded-full bg-[var(--brass)]/15 text-[var(--brass)] flex items-center justify-center text-xs font-semibold">4</span>
                <p>The cursor <strong>auto-advances</strong> to the next shot after each entry</p>
              </div>
            </div>
            <p className="text-xs text-muted">On desktop: use arrow keys to navigate, number keys to score, X for inner ten.</p>
            <button
              onClick={() => { setShowHelp(false); try { localStorage.setItem('sub12-score-help-seen', '1') } catch { /* localStorage unavailable */ } }}
              className="w-full py-2.5 rounded bg-[var(--brass)] text-inverse text-sm font-medium hover:opacity-90 transition-opacity"
            >
              Got it
            </button>
          </div>
        </div>
      )}

      <ConfirmDialog
        open={confirmDeleteDraft}
        title="Delete draft?"
        message="This score card draft will be permanently deleted. This cannot be undone."
        confirmLabel={deleteDraftMutation.isPending ? 'Deleting...' : 'Delete'}
        onConfirm={() => {
          if (!deleteDraftMutation.isPending) deleteDraftMutation.mutate()
        }}
        onCancel={() => {
          if (!deleteDraftMutation.isPending) setConfirmDeleteDraft(false)
        }}
      />

      {editingFile && (
        <ImageEditor
          file={editingFile}
          onSave={onEdited}
          onCancel={() => setEditingFile(null)}
        />
      )}
    </div>
  )
}
