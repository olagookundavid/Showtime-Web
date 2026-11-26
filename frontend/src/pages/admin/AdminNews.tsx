import { useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import {
    ArrowTopRightOnSquareIcon,
    NewspaperIcon,
    PencilSquareIcon,
    PhotoIcon,
    PlayCircleIcon,
    PlusIcon,
    TrashIcon,
} from '@heroicons/react/24/outline';
import { PlayIcon } from '@heroicons/react/24/solid';
import {
    getNews, createNews, updateNews, deleteNews,
} from '../../services';
import type { News, CreateNewsPayload } from '../../types';
import { Button, Checkbox, Field, ImageUploadField, Input, Modal, Select, Textarea, DataTable, type Column, RowActions, ConfirmDialog, ConfirmSummary, RichTextEditor, DashboardPageHeader, NewsHomepageSettings } from '../../components';
import { parseYouTubeId, youTubeThumbnailUrl, getApiErrorMessage, isRichTextEmpty } from '../../utils';
import { COMMISSIONERS_NOTE_CATEGORY, COMMISSIONERS_NOTE_COVER, FANTASY_NEWS_CATEGORIES, NEWS_CATEGORIES } from '../../constants';
import { Link } from 'react-router-dom';
import { useAuth } from '../../contexts';

interface ArticleForm {
    title: string; excerpt: string; content: string;
    featured_image: string; featured_media_type: 'image' | 'youtube'; featured_youtube_url: string;
    author: string; category: string; comments_enabled: boolean;
}

const emptyForm: ArticleForm = {
    title: '', excerpt: '', content: '',
    featured_image: '', featured_media_type: 'image', featured_youtube_url: '',
    author: '', category: '', comments_enabled: true,
};

const CATEGORIES = NEWS_CATEGORIES;

const PAGE_SIZE = 10;
const NO_ROWS: News[] = [];

const toForm = (n: News): ArticleForm => {
    // Find matching category case-insensitively
    const dbCategory = n.category || 'General';
    const matchedCategory = CATEGORIES.find(c => c.toLowerCase() === dbCategory.toLowerCase()) || 'General';
    return {
        title: n.title, excerpt: n.excerpt || '', content: n.content,
        featured_image: n.featured_image || '',
        featured_media_type: n.featured_media_type === 'youtube' ? 'youtube' : 'image',
        featured_youtube_url: n.featured_youtube_url || '',
        author: n.author || '', category: matchedCategory,
        comments_enabled: n.comments_enabled ?? true,
    };
};

const formatDate = (iso?: string) => (iso ? new Date(iso).toLocaleDateString() : undefined);

type PendingAction = { kind: 'save' } | { kind: 'delete'; article: News };

export const AdminNews = () => {
    const queryClient = useQueryClient();
    const { user } = useAuth();
    const [page, setPage] = useState(1);
    const [search, setSearch] = useState('');
    const [category, setCategory] = useState('');

    const { data: newsData, isLoading: loading } = useQuery({
        queryKey: ['adminNews', page, search, category],
        queryFn: () => getNews(page, PAGE_SIZE, search, category),
        placeholderData: (prev) => prev,
    });

    const articles = newsData?.data ?? NO_ROWS;
    const totalPages = newsData?.total_pages || 1;

    const [showModal, setShowModal] = useState(false);
    const [editingId, setEditingId] = useState<string | null>(null);
    const [form, setForm] = useState<ArticleForm>(emptyForm);
    const [pendingAction, setPendingAction] = useState<PendingAction | null>(null);
    const [busy, setBusy] = useState(false);

    const set = <K extends keyof ArticleForm>(field: K, value: ArticleForm[K]) =>
        setForm(prev => ({ ...prev, [field]: value }));
    // The photo that will be saved: the one uploaded, else (for a Commissioner's
    // Note only) the commissioner's banner.
    const coverImage = form.featured_image
        || (form.category === COMMISSIONERS_NOTE_CATEGORY ? COMMISSIONERS_NOTE_COVER : '');
    // The author starts as whoever is posting, so every new article says who put it up.
    const openCreate = () => { setEditingId(null); setForm({ ...emptyForm, author: user?.name ?? '' }); setShowModal(true); };

    const requestSave = () => {
        if (!form.title.trim()) {
            toast.error('Please enter a title.');
            return;
        }
        if (!form.author.trim()) {
            toast.error('Please enter the author, so readers know who put this up.');
            return;
        }
        if (isRichTextEmpty(form.content)) {
            toast.error('Please write the article content.');
            return;
        }
        if (form.featured_media_type === 'youtube' && !parseYouTubeId(form.featured_youtube_url)) {
            toast.error('Please enter a valid YouTube link for the featured video.');
            return;
        }
        // No article goes up without a cover. Commissioner's Notes have their own banner.
        if (form.featured_media_type === 'image' && !coverImage) {
            toast.error('Please add a cover photo, or switch to a YouTube video, before publishing.');
            return;
        }
        setPendingAction({ kind: 'save' });
    };

    // The modal closes and `busy` clears in the same synchronous step, so the image
    // field unmounts while still marked committed and keeps the uploaded image.
    const confirmPendingAction = async () => {
        if (!pendingAction) return;
        setBusy(true);
        try {
            if (pendingAction.kind === 'save') {
                const payload: CreateNewsPayload = {
                    title: form.title,
                    excerpt: form.excerpt, content: form.content,
                    featured_image: coverImage,
                    featured_media_type: form.featured_media_type,
                    featured_youtube_url: form.featured_media_type === 'youtube' ? form.featured_youtube_url : '',
                    author: form.author, category: form.category,
                    comments_enabled: form.comments_enabled,
                };
                if (editingId) await updateNews(editingId, payload);
                else await createNews(payload);
                toast.success(editingId ? 'Article updated.' : 'Article published.');
                setShowModal(false);
            } else {
                await deleteNews(pendingAction.article.id);
                toast.success('Article deleted.');
            }
            queryClient.invalidateQueries({ queryKey: ['adminNews'] });
            setPendingAction(null);
        } catch (err) {
            toast.error(getApiErrorMessage(err, pendingAction.kind === 'save' ? 'Failed to save article.' : 'Failed to delete article.'));
            setPendingAction(null);
        } finally {
            setBusy(false);
        }
    };

    const columns = useMemo<Column<News>[]>(() => [
        {
            header: 'Title',
            accessor: 'title',
            sortable: true,
            cell: (n) => (
                <div className="min-w-0">
                    <div className="font-semibold text-sm text-gray-900 dark:text-white wrap-break-word">{n.title}</div>
                    <div className="text-xs text-gray-500 dark:text-gray-400 truncate">{n.slug}</div>
                </div>
            ),
        },
        { header: 'Author', accessor: 'author', sortable: true, cell: (n) => n.author || '—' },
        {
            header: 'Category',
            cell: (n) => (
                <span className="px-2 py-1 bg-blue-100 dark:bg-blue-900/30 text-blue-800 dark:text-blue-400 rounded-full text-xs font-bold whitespace-nowrap">
                    {n.category || 'General'}
                </span>
            ),
        },
        {
            header: 'Published',
            accessor: 'published_at',
            sortable: true,
            cell: (n) => <span className="whitespace-nowrap">{formatDate(n.published_at) || '—'}</span>,
        },
        {
            header: 'Actions',
            align: 'right',
            cell: (n) => (
                <RowActions
                    label={`Actions for ${n.title}`}
                    actions={[
                        { label: 'View', icon: ArrowTopRightOnSquareIcon, href: `/news/${n.slug}` },
                        {
                            label: 'Edit',
                            icon: PencilSquareIcon,
                            onSelect: () => { setEditingId(n.id); setForm(toForm(n)); setShowModal(true); },
                        },
                        { label: 'Delete', icon: TrashIcon, danger: true, onSelect: () => setPendingAction({ kind: 'delete', article: n }) },
                    ]}
                />
            ),
        },
    ], []);

    const dialog = pendingAction?.kind === 'delete'
        ? {
            title: 'Delete this article?',
            description: 'This action cannot be undone.',
            confirmLabel: 'Delete Article',
            tone: 'warning' as const,
            icon: TrashIcon,
            body: (
                <ConfirmSummary rows={[
                    ['Title', pendingAction.article.title],
                    ['Category', pendingAction.article.category || 'General'],
                    ['Published', formatDate(pendingAction.article.published_at)],
                ]} />
            ),
        }
        : {
            title: editingId ? 'Save changes to this article?' : 'Publish this article?',
            description: undefined,
            confirmLabel: editingId ? 'Save Changes' : 'Publish Article',
            tone: 'info' as const,
            icon: editingId ? PencilSquareIcon : NewspaperIcon,
            body: (
                <ConfirmSummary rows={[
                    ['Title', form.title],
                    ['Category', form.category],
                    ['Author', form.author],
                    ['Comments', form.comments_enabled ? 'Enabled' : 'Disabled'],
                ]} />
            ),
        };

    const videoId = parseYouTubeId(form.featured_youtube_url);

    return (
        <div className="space-y-6">
            <DashboardPageHeader
                title="News"
                subtitle="Write, publish and manage news articles."
                actions={
                    <Button icon={PlusIcon} onClick={openCreate} className="w-full sm:w-auto">
                        Add Article
                    </Button>
                }
            />

            <NewsHomepageSettings />

            <DataTable
                data={articles}
                columns={columns}
                getRowId={(n) => n.id}
                loading={loading}
                searchPlaceholder="Search title, author, category"
                onSearchSubmit={(q) => { setSearch(q.trim()); setPage(1); }}
                serverPage={page}
                totalServerPages={totalPages}
                onPageChange={setPage}
                itemsPerPage={PAGE_SIZE}
                emptyMessage={search || category ? 'No articles match these filters.' : 'No articles found.'}
                headerActions={
                    <Select
                        value={category}
                        onChange={(e) => { setCategory(e.target.value); setPage(1); }}
                        aria-label="Filter by category"
                        className="w-full sm:w-48"
                    >
                        <option value="">All Categories</option>
                        {CATEGORIES.map(c => <option key={c} value={c}>{c}</option>)}
                    </Select>
                }
            />

            {showModal && (
                <Modal
                    open
                    onClose={() => setShowModal(false)}
                    title={editingId ? 'Edit Article' : 'New Article'}
                    maxWidth="2xl"
                    footer={
                        <>
                            <Button variant="secondary" onClick={() => setShowModal(false)}>Cancel</Button>
                            <Button onClick={requestSave} disabled={busy}>
                                {editingId ? 'Update Article' : 'Publish Article'}
                            </Button>
                        </>
                    }
                >
                    <div className="space-y-4">
                            <Field label="Title *" htmlFor="news-title">
                                <Input id="news-title" type="text" value={form.title} onChange={e => set('title', e.target.value)} placeholder="Article title" />
                            </Field>
                            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                                <Field label="Author *" htmlFor="news-author">
                                    <Input id="news-author" type="text" value={form.author} onChange={e => set('author', e.target.value)} placeholder="Author name" />
                                </Field>
                                <Field label="Category" htmlFor="news-category">
                                    <Select id="news-category" value={form.category} onChange={e => set('category', e.target.value)}>
                                        <option value="">Select a category</option>
                                        {CATEGORIES.map(c => <option key={c} value={c}>{c}</option>)}
                                    </Select>
                                </Field>
                            </div>
                            {FANTASY_NEWS_CATEGORIES.includes(form.category) && (
                                <p className="rounded-lg bg-sffl-red/10 px-3 py-2 text-xs text-gray-700 dark:text-gray-200">
                                    To show this article at the top of the Fantasy page, add it from the{' '}
                                    <Link to="/admin/fantasy-carousel" className="font-bold text-sffl-red underline">
                                        Fantasy Carousel
                                    </Link>{' '}
                                    page after saving. You can also write Fantasy articles there with quick add, which
                                    puts them on the carousel straight away.
                                </p>
                            )}
                            <Field label="Excerpt" htmlFor="news-excerpt">
                                <Textarea id="news-excerpt" value={form.excerpt} onChange={e => set('excerpt', e.target.value)} rows={2} placeholder="Short summary" />
                            </Field>
                            <Field label="Content *" htmlFor="news-content">
                                <RichTextEditor id="news-content" value={form.content} onChange={v => set('content', v)} />
                            </Field>
                            <label className="flex items-center justify-between gap-4 p-3.5 bg-gray-50 dark:bg-gray-700/50 rounded-xl border border-gray-200 dark:border-gray-600 cursor-pointer">
                                <span className="min-w-0">
                                    <span className="block text-sm font-bold text-gray-800 dark:text-white">Enable Comments</span>
                                    <span className="block text-xs text-gray-500 dark:text-gray-400">Allow logged-in users to discuss and comment on this article</span>
                                </span>
                                <Checkbox
                                    checked={form.comments_enabled}
                                    onChange={e => set('comments_enabled', e.target.checked)}
                                />
                            </label>
                            <div className="space-y-3">
                                <span className="block text-sm font-bold text-gray-700 dark:text-gray-300">Cover *</span>
                                <div className="flex flex-wrap gap-2">
                                    {(['image', 'youtube'] as const).map(t => (
                                        <Button
                                            key={t}
                                            variant={form.featured_media_type === t ? 'primary' : 'secondary'}
                                            icon={t === 'image' ? PhotoIcon : PlayCircleIcon}
                                            onClick={() => set('featured_media_type', t)}
                                        >
                                            {t === 'image' ? 'Photo' : 'YouTube Video'}
                                        </Button>
                                    ))}
                                </div>
                                {form.featured_media_type === 'image' ? (
                                    <ImageUploadField
                                        label="Cover photo *"
                                        value={form.featured_image}
                                        onChange={(url) => set('featured_image', url)}
                                        folder="news"
                                        maxSizeMB={10}
                                        compression={{ maxSizeMB: 2, maxWidthOrHeight: 2560 }}
                                        helperText={form.category === COMMISSIONERS_NOTE_CATEGORY
                                            ? "Optional for a Commissioner's Note: the commissioner's banner is used when you add none."
                                            : "Required. JPG, PNG or WEBP. Max 10MB (will be compressed)."}
                                        isCommitted={busy}
                                    />
                                ) : (
                                    <div className="space-y-2">
                                        <Input
                                            type="text"
                                            value={form.featured_youtube_url}
                                            onChange={e => set('featured_youtube_url', e.target.value)}
                                            placeholder="https://www.youtube.com/watch?v=..."
                                            aria-label="YouTube link"
                                        />
                                        {videoId ? (
                                            <div className="relative w-48 max-w-full rounded-lg overflow-hidden">
                                                <img src={youTubeThumbnailUrl(videoId)} alt="Video preview" className="w-full" />
                                                <div className="absolute inset-0 flex items-center justify-center">
                                                    <div className="w-8 h-8 bg-sffl-red/90 rounded-full flex items-center justify-center">
                                                        <PlayIcon className="w-4 h-4 text-white ml-0.5" aria-hidden="true" />
                                                    </div>
                                                </div>
                                            </div>
                                        ) : form.featured_youtube_url ? (
                                            <p className="text-xs text-red-500">Not a recognizable YouTube link yet.</p>
                                        ) : (
                                            <p className="text-xs text-gray-500 dark:text-gray-400">Paste a YouTube link — the video will be embedded on the article page.</p>
                                        )}
                                    </div>
                                )}
                            </div>
                        </div>
                </Modal>
            )}

            <ConfirmDialog
                open={pendingAction !== null}
                title={dialog.title}
                description={dialog.description}
                body={dialog.body}
                confirmLabel={dialog.confirmLabel}
                tone={dialog.tone}
                icon={dialog.icon}
                pending={busy}
                onConfirm={confirmPendingAction}
                onCancel={() => setPendingAction(null)}
            />
        </div>
    );
};
