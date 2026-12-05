import React, { useEffect, useState } from 'react';
import {
  X,
  Share2,
  Download,
  Copy,
  Check,
  FileText,
  Image as ImageIcon,
  QrCode,
  MessageSquare,
  Send,
  ExternalLink,
  Volume2,
  Square,
} from 'lucide-react';
import {
  apiFetch,
  getActiveTenantQuery,
  getAuthToken,
  setAuthToken,
  type Edition,
  type Page,
  type Section,
  type SectionComment,
  type Tenant,
} from '../lib/api';
import { trackReaderEvent } from '../lib/telemetry';

interface SectionArticleModalProps {
  tenant: Tenant;
  edition: Edition;
  page?: Page;
  section: Section;
  onClose?: () => void;
  isStandalonePage?: boolean;
}

export const SectionArticleModal: React.FC<SectionArticleModalProps> = ({
  tenant,
  edition,
  section,
  onClose,
  isStandalonePage = false,
}) => {
  const canSmartText = tenant.features.smart_text_view;
  const [activeTab, setActiveTab] = useState<'smart_text' | 'clip'>(canSmartText ? 'smart_text' : 'clip');
  const [readerTheme, setReaderTheme] = useState<'light' | 'sepia' | 'dark'>('light');
  const [fontSize, setFontSize] = useState<number>(18);
  const [copied, setCopied] = useState(false);
  const [sharingBusy, setSharingBusy] = useState(false);
  const [speaking, setSpeaking] = useState(false);

  // Stage-2 Pre-Wired Comments State (Active only when tenant.features.comments_enabled == true)
  const [comments, setComments] = useState<SectionComment[]>([]);
  const [commentInput, setCommentInput] = useState('');
  const [commentMsg, setCommentMsg] = useState('');
  const [showAuthBox, setShowAuthBox] = useState(false);
  const [authMode, setAuthMode] = useState<'login' | 'register'>('register');
  const [authUsername, setAuthUsername] = useState('');
  const [authFullName, setAuthFullName] = useState('');
  const [authPassword, setAuthPassword] = useState('');

  const hostClean = window.location.hostname.replace(/^www\./i, '').toLowerCase();
  const domainClean = (tenant.domain || '').replace(/^www\./i, '').toLowerCase();
  const onCustomDomain =
    (domainClean !== '' && hostClean === domainClean) || hostClean.endsWith('.localhost');
  const tenantQ = onCustomDomain ? '' : getActiveTenantQuery();
  const qSuffix = tenantQ ? `?tenant=${encodeURIComponent(tenantQ)}` : '';
  const clipImageURL = `/api/v1/public/share/clip/${section.id}.png${qSuffix}`;
  const clipDownloadURL = `/api/v1/public/share/clip/${section.id}.png?download=1${tenantQ ? `&tenant=${encodeURIComponent(tenantQ)}` : ''}`;
  const storyShareURL = `${window.location.origin}/e/${edition.slug}/s/${section.slug}${qSuffix}`;

  useEffect(() => {
    const openedAt = Date.now();
    if (!isStandalonePage) {
      trackReaderEvent({
        event_type: 'story_open',
        edition_id: edition.id,
        section_id: section.id,
        page_number: section.page_number,
        meta_label: section.headline,
      });
    }

    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape' && onClose && !isStandalonePage) {
        onClose();
      }
    };
    window.addEventListener('keydown', onKeyDown);

    return () => {
      window.removeEventListener('keydown', onKeyDown);
      if ('speechSynthesis' in window) {
        window.speechSynthesis.cancel();
      }
      const elapsedSec = Math.round((Date.now() - openedAt) / 1000);
      if (elapsedSec >= 3) {
        trackReaderEvent({
          event_type: 'story_read_time',
          edition_id: edition.id,
          section_id: section.id,
          page_number: section.page_number,
          meta_label: section.headline,
          duration_sec: Math.min(1800, elapsedSec),
        });
      }
    };
  }, [section.id, edition.id, section.page_number, section.headline, isStandalonePage, onClose]);

  const toggleReadAloud = () => {
    if (!('speechSynthesis' in window)) return;
    if (speaking) {
      window.speechSynthesis.cancel();
      setSpeaking(false);
      return;
    }
    const utter = new SpeechSynthesisUtterance(`${section.headline}. ${section.body_unicode}`);
    utter.lang = tenant.default_lang === 'kn' ? 'kn-IN' : tenant.default_lang || 'en-IN';
    utter.onend = () => setSpeaking(false);
    utter.onerror = () => setSpeaking(false);
    window.speechSynthesis.cancel();
    window.speechSynthesis.speak(utter);
    setSpeaking(true);
    trackReaderEvent({
      event_type: 'read_aloud',
      edition_id: edition.id,
      section_id: section.id,
      page_number: section.page_number,
      meta_label: section.headline,
    });
  };

  useEffect(() => {
    if (!tenant.features.comments_enabled) return;
    apiFetch<{ enabled: boolean; comments: SectionComment[] }>(`/api/v1/public/sections/${section.id}/comments`)
      .then((d) => setComments(d.comments || []))
      .catch(() => {});
  }, [section.id, tenant.features.comments_enabled]);

  const handleCopyLink = async () => {
    await navigator.clipboard.writeText(storyShareURL);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  const handleWhatsAppShare = async () => {
    setSharingBusy(true);
    try {
      const shareText = `*${section.headline}*\n${tenant.name} (${edition.edition_date}, Pg ${section.page_number})\nRead full interactive story: ${storyShareURL}`;

      // On mobile browsers supporting Web Share Level 2, attach the Branded QR Newspaper Clipping PNG directly!
      if (navigator.share && navigator.canShare) {
        try {
          const resp = await fetch(clipImageURL);
          if (resp.ok) {
            const blob = await resp.blob();
            const file = new File([blob], `${section.slug}.png`, { type: 'image/png' });
            if (navigator.canShare({ files: [file] })) {
              await navigator.share({
                title: section.headline,
                text: shareText,
                files: [file],
              });
              return;
            }
          }
        } catch {
          // Fall through to standard wa.me link share
        }
      }
      window.open(`https://wa.me/?text=${encodeURIComponent(shareText)}`, '_blank', 'noopener,noreferrer');
    } finally {
      setSharingBusy(false);
    }
  };

  const handleReaderAuth = async (e: React.FormEvent) => {
    e.preventDefault();
    setCommentMsg('');
    try {
      const endpoint = authMode === 'register' ? '/api/v1/auth/register-reader' : '/api/v1/auth/login';
      const data = await apiFetch<{ token: string }>(endpoint, {
        method: 'POST',
        body: JSON.stringify({
          username: authUsername,
          email: `${authUsername}@reader.local`,
          full_name: authFullName || authUsername,
          password: authPassword,
        }),
      });
      setAuthToken(data.token);
      setShowAuthBox(false);
      setCommentMsg('Signed in! You can now post comments.');
    } catch (err: unknown) {
      setCommentMsg(err instanceof Error ? err.message : 'Authentication failed');
    }
  };

  const handleSubmitComment = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!commentInput.trim()) return;
    if (!getAuthToken()) {
      setShowAuthBox(true);
      return;
    }
    try {
      const created = await apiFetch<SectionComment>(`/api/v1/public/sections/${section.id}/comments`, {
        method: 'POST',
        body: JSON.stringify({ content: commentInput }),
      });
      setCommentInput('');
      if (created.status === 'approved') {
        setComments((prev) => [created, ...prev]);
        setCommentMsg('Comment published!');
      } else {
        setCommentMsg('Comment submitted for editor moderation.');
      }
    } catch (err: unknown) {
      if (err instanceof Error && err.message.includes('401')) {
        setShowAuthBox(true);
      } else {
        setCommentMsg(err instanceof Error ? err.message : 'Failed to post comment');
      }
    }
  };

  const themeClasses =
    readerTheme === 'dark'
      ? 'bg-slate-900 text-slate-100'
      : readerTheme === 'sepia'
      ? 'bg-[#f6efe2] text-stone-900'
      : 'bg-white text-slate-900';

  const cardBody = (
    <div className="flex flex-col w-full max-w-4xl rounded-2xl bg-white shadow-2xl overflow-hidden border border-slate-200 max-h-[92vh]">
      {/* Modal Header Bar */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-slate-200 bg-slate-950 px-5 py-3.5 text-white">
        <div className="flex items-center gap-2.5">
          <span className="rounded bg-red-700 px-2 py-0.5 text-xs font-bold uppercase tracking-wider">
            {section.category || 'News'}
          </span>
          <span className="text-xs text-slate-300">
            {edition.title} • {edition.edition_date} • Page {section.page_number}
          </span>
        </div>

        <div className="flex items-center gap-2">
          {canSmartText && (
            <div className="flex rounded-lg bg-slate-800 p-0.5 text-xs">
              <button
                onClick={() => setActiveTab('smart_text')}
                className={`flex items-center gap-1.5 rounded-md px-3 py-1.5 font-medium transition cursor-pointer ${
                  activeTab === 'smart_text' ? 'bg-white text-slate-950 shadow' : 'text-slate-300 hover:text-white'
                }`}
              >
                <FileText className="h-3.5 w-3.5" /> Smart Text
              </button>
              <button
                onClick={() => setActiveTab('clip')}
                className={`flex items-center gap-1.5 rounded-md px-3 py-1.5 font-medium transition cursor-pointer ${
                  activeTab === 'clip' ? 'bg-white text-slate-950 shadow' : 'text-slate-300 hover:text-white'
                }`}
              >
                <ImageIcon className="h-3.5 w-3.5" /> Newspaper Clip
              </button>
            </div>
          )}

          {!isStandalonePage && onClose && (
            <button
              onClick={onClose}
              className="rounded-lg p-1.5 text-slate-300 hover:bg-white/15 hover:text-white cursor-pointer"
              title="Close"
            >
              <X className="h-5 w-5" />
            </button>
          )}
        </div>
      </div>

      {/* Scrollable Content Region */}
      <div className={`flex-1 overflow-y-auto transition-colors ${activeTab === 'smart_text' ? themeClasses : 'bg-stone-100'}`}>
        {activeTab === 'smart_text' ? (
          <div className="mx-auto max-w-2xl px-6 py-7">
            {/* Reader Typography & Theme Controls */}
            <div className="mb-5 flex flex-wrap items-center justify-between gap-2 border-b border-current/10 pb-3 text-xs">
              <div className="flex items-center gap-1.5">
                <span className="opacity-70">Theme:</span>
                {(['light', 'sepia', 'dark'] as const).map((t) => (
                  <button
                    key={t}
                    onClick={() => setReaderTheme(t)}
                    className={`rounded px-2.5 py-1 capitalize font-medium border cursor-pointer ${
                      readerTheme === t ? 'border-red-600 font-bold' : 'border-current/20 opacity-75'
                    }`}
                  >
                    {t}
                  </button>
                ))}
              </div>
              <div className="flex items-center gap-1.5">
                {tenant.features.read_aloud_enabled && typeof window !== 'undefined' && 'speechSynthesis' in window && (
                  <button
                    type="button"
                    onClick={toggleReadAloud}
                    className="mr-2 flex items-center gap-1 rounded border border-current/25 px-2.5 py-0.5 font-semibold cursor-pointer"
                  >
                    {speaking ? <Square className="h-3 w-3 text-red-600" /> : <Volume2 className="h-3.5 w-3.5 text-red-600" />}
                    {speaking ? 'Stop' : 'Listen'}
                  </button>
                )}
                <button
                  onClick={() => setFontSize((s) => Math.max(14, s - 2))}
                  className="rounded border border-current/20 px-2 py-0.5 font-semibold cursor-pointer"
                >
                  A-
                </button>
                <span className="opacity-75">{fontSize}px</span>
                <button
                  onClick={() => setFontSize((s) => Math.min(28, s + 2))}
                  className="rounded border border-current/20 px-2 py-0.5 font-semibold cursor-pointer"
                >
                  A+
                </button>
              </div>
            </div>

            <h1 id="article-modal-headline" className="font-editorial text-2xl sm:text-3xl font-bold leading-tight mb-3">
              {section.headline}
            </h1>
            {section.subheadline && (
              <p className="text-base sm:text-lg opacity-80 font-medium mb-5 leading-snug">
                {section.subheadline}
              </p>
            )}

            <div
              style={{ fontSize: `${fontSize}px`, lineHeight: 1.78 }}
              className="font-editorial space-y-4 text-justify"
            >
              {(() => {
                // Reflow legacy column-wrapped print lines into continuous reader paragraphs while collapsing stray Kannada syllable kerning
                const syl = '[\\u0C95-\\u0CB9\\u0CDE](?:\\u0CCD[\\u0C95-\\u0CB9\\u0CDE])*[\\u0CBE-\\u0CCC\\u0CD5\\u0CD6\\u0C82\\u0C83]*|[\\u0C85-\\u0C94\\u0CE0\\u0CE1][\\u0C82\\u0C83]*';
                const kernRe = new RegExp(`(^|\\s)(${syl})(?:[ \\t]+(${syl})){2,}(?=\\s|$|[.,;:!?)"'\\u201d])`, 'g');
                const cleanText = (section.body_unicode || '')
                  .replace(/\r\n/g, '\n')
                  .replace(kernRe, (m) => {
                    const lead = /^\s/.test(m) ? m[0] : '';
                    return lead + m.trim().replace(/[ \t]+/g, '');
                  });

                const joinWrapped = (chunk: string) =>
                  chunk
                    .split('\n')
                    .map((l) => l.trim())
                    .filter(Boolean)
                    .reduce((acc, line) => {
                      if (!acc) return line;
                      if (/[A-Za-z]-$/.test(acc) && /^[A-Za-z]/.test(line)) {
                        return acc.slice(0, -1) + line;
                      }
                      if (/^[\u0CBE-\u0CCD\u0C82\u0C83]/.test(line)) {
                        return acc + line;
                      }
                      return acc + ' ' + line;
                    }, '');

                const blocks = cleanText
                  .split(/\n{2,}/)
                  .map(joinWrapped)
                  .filter(Boolean);

                const shortWraps = blocks.filter((b) => b.length <= 72 && !/[.?!।:;”"']$/.test(b)).length;
                let paragraphs = blocks;
                if (blocks.length > 2 && shortWraps >= 2) {
                  const sortedLens = blocks.map((b) => b.length).sort((a, b) => a - b);
                  const medianLen = sortedLens[Math.floor(sortedLens.length / 2)] || 40;
                  const merged: string[] = [];
                  let cur = '';
                  for (const blk of blocks) {
                    if (!cur) {
                      cur = blk;
                      continue;
                    }
                    const endsSentence = /[.?!।][”"']?$/.test(cur);
                    const breakHere =
                      (endsSentence && (blk.length > 0 && cur.length >= 260)) ||
                      (endsSentence && cur.length <= medianLen * 0.78 && !/[(\[,]$/.test(cur));
                    if (breakHere) {
                      merged.push(cur);
                      cur = blk;
                    } else if (/[A-Za-z]-$/.test(cur) && /^[A-Za-z]/.test(blk)) {
                      cur = cur.slice(0, -1) + blk;
                    } else {
                      cur = cur + ' ' + blk;
                    }
                  }
                  if (cur) merged.push(cur);
                  paragraphs = merged;
                }

                return paragraphs.map((p, idx) => (
                  <p key={idx} className="leading-relaxed">
                    {p}
                  </p>
                ));
              })()}
            </div>
          </div>
        ) : (
          <div className="flex flex-col items-center p-4 sm:p-6">
            <div className="mb-3 flex items-center gap-2 text-xs text-slate-600">
              <QrCode className="h-4 w-4 text-emerald-700" />
              <span>Branded Masthead + Scannable QR Newspaper Clipping (Ready for WhatsApp Forwarding)</span>
            </div>
            <img
              src={clipImageURL}
              alt={section.headline}
              className="max-w-full h-auto rounded-lg shadow-lg border border-slate-300 bg-white"
            />
          </div>
        )}

        {/* Stage-2 Ready Reader Comments Module (Rendered ONLY when enabled for this Client) */}
        {tenant.features.comments_enabled && (
          <div className="mx-auto max-w-2xl border-t border-current/15 px-6 py-6">
            <div className="flex items-center gap-2 mb-4">
              <MessageSquare className="h-4 w-4 text-red-600" />
              <h3 className="font-bold text-sm uppercase tracking-wider">
                Reader Discussion ({comments.length})
              </h3>
            </div>

            {showAuthBox && (
              <form onSubmit={handleReaderAuth} className="mb-4 rounded-xl border border-slate-300 bg-slate-50 p-4 text-slate-900 space-y-3">
                <div className="flex items-center justify-between text-xs font-semibold">
                  <span>{authMode === 'register' ? 'Create Reader Account to Comment' : 'Reader Sign In'}</span>
                  <button
                    type="button"
                    onClick={() => setAuthMode(authMode === 'register' ? 'login' : 'register')}
                    className="text-blue-700 underline cursor-pointer"
                  >
                    {authMode === 'register' ? 'Already have an account? Sign in' : 'New reader? Register'}
                  </button>
                </div>
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  <input
                    required
                    placeholder="Username"
                    value={authUsername}
                    onChange={(e) => setAuthUsername(e.target.value)}
                    className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm bg-white"
                  />
                  {authMode === 'register' && (
                    <input
                      placeholder="Display Name"
                      value={authFullName}
                      onChange={(e) => setAuthFullName(e.target.value)}
                      className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm bg-white"
                    />
                  )}
                  <input
                    required
                    type="password"
                    placeholder="Password (min 6 chars)"
                    value={authPassword}
                    onChange={(e) => setAuthPassword(e.target.value)}
                    className="rounded-lg border border-slate-300 px-3 py-1.5 text-sm bg-white"
                  />
                </div>
                <button type="submit" className="rounded-lg bg-slate-900 px-4 py-1.5 text-xs font-semibold text-white cursor-pointer">
                  {authMode === 'register' ? 'Register & Continue' : 'Sign In'}
                </button>
              </form>
            )}

            <form onSubmit={handleSubmitComment} className="flex gap-2 mb-4">
              <input
                value={commentInput}
                onChange={(e) => setCommentInput(e.target.value)}
                placeholder="Share your perspective on this story..."
                className="flex-1 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-sm text-slate-900"
              />
              <button
                type="submit"
                className="flex items-center gap-1.5 rounded-lg bg-red-700 px-4 py-2 text-xs font-semibold text-white hover:bg-red-800 cursor-pointer"
              >
                <Send className="h-3.5 w-3.5" /> Post
              </button>
            </form>
            {commentMsg && <p className="text-xs text-emerald-700 font-medium mb-3">{commentMsg}</p>}

            <div className="space-y-3">
              {comments.map((c) => (
                <div key={c.id} className="rounded-lg border border-current/10 p-3 text-sm">
                  <div className="flex justify-between text-xs opacity-70 mb-1">
                    <span className="font-semibold">{c.author_name}</span>
                    <span>{new Date(c.created_at).toLocaleDateString()}</span>
                  </div>
                  <p>{c.content}</p>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Viral WhatsApp & Clipping Action Footer */}
      {tenant.features.whatsapp_share && (
        <div className="flex flex-wrap items-center justify-between gap-2 border-t border-slate-200 bg-slate-50 px-5 py-3">
          <div className="flex flex-wrap items-center gap-2">
            <button
              disabled={sharingBusy}
              onClick={handleWhatsAppShare}
              className="flex items-center gap-2 rounded-lg bg-[#15803d] px-4 py-2 text-xs font-bold text-white shadow hover:bg-[#166534] cursor-pointer"
            >
              <Share2 className="h-4 w-4" />
              {sharingBusy ? 'Preparing Clip...' : 'Share on WhatsApp'}
            </button>

            <a
              href={clipDownloadURL}
              className="flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-100"
            >
              <Download className="h-3.5 w-3.5" /> Download QR Clip
            </a>

            <button
              onClick={handleCopyLink}
              className="flex items-center gap-1.5 rounded-lg border border-slate-300 bg-white px-3.5 py-2 text-xs font-semibold text-slate-800 hover:bg-slate-100 cursor-pointer"
            >
              {copied ? <Check className="h-3.5 w-3.5 text-emerald-600" /> : <Copy className="h-3.5 w-3.5" />}
              {copied ? 'Link Copied!' : 'Copy Story Link'}
            </button>
          </div>

          {!isStandalonePage && (
            <a
              href={storyShareURL}
              target="_blank"
              rel="noreferrer"
              className="flex items-center gap-1 text-xs font-medium text-slate-500 hover:text-slate-900"
            >
              Standalone URL <ExternalLink className="h-3.5 w-3.5" />
            </a>
          )}
        </div>
      )}
    </div>
  );

  if (isStandalonePage) {
    return <div className="flex justify-center py-6 px-3">{cardBody}</div>;
  }

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-labelledby="article-modal-headline"
      onClick={onClose}
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/70 p-3 sm:p-5 backdrop-blur-xs"
    >
      <div onClick={(e) => e.stopPropagation()} className="w-full max-w-4xl flex justify-center">
        {cardBody}
      </div>
    </div>
  );
};
