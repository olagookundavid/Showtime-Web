import { useEffect } from 'react';
import { useQuery } from '@tanstack/react-query';
import { useParams, Link } from 'react-router-dom';
import { getNewsBySlug, getNews } from '../../services';
import { Loader, LightboxImage, RichContent, YouTubeEmbed, CommentSection, BackButton, NewsCoverFallback } from '../../components';
import { parseYouTubeId } from '../../utils';
import { COMMISSIONERS_NOTE_CATEGORY, COMMISSIONERS_NOTE_COVER } from '../../constants';

export const NewsDetail = () => {
    const { slug } = useParams<{ slug: string }>();

    const { data: articleData, isLoading: loadingArticle } = useQuery({
        queryKey: ['publicNews', slug],
        queryFn: () => getNewsBySlug(slug!),
        enabled: !!slug,
    });

    const { data: relatedNewsData, isLoading: loadingRelated } = useQuery({
        queryKey: ['publicNews', 'related', 4],
        queryFn: () => getNews(1, 4),
    });

    const article = articleData || null;
    const relatedNews = relatedNewsData?.data || [];
    const loading = loadingArticle || loadingRelated;

    useEffect(() => {
        window.scrollTo({ top: 0, behavior: 'smooth' });
    }, [slug]);

    if (loading) {
        return <Loader />;
    }

    if (!article) {
        return (
            <div className="text-center py-20">
                <h1 className="text-4xl font-black text-sffl-navy mb-4">Article Not Found</h1>
                <BackButton fallback="/news">Back to News</BackButton>
            </div>
        );
    }

    return (
        <div className="space-y-6">
            {/* Back Button */}
            <div className="px-1">
                <BackButton fallback="/news" />
            </div>

            {/* Article Header */}
            <div className="bg-white dark:bg-gray-800 overflow-hidden shadow-xl">
                {/* Featured Media: YouTube embed or photo */}
                {(() => {
                    const heroVideoId = article.featured_media_type === 'youtube'
                        ? parseYouTubeId(article.featured_youtube_url)
                        : null;
                    if (heroVideoId) {
                        return (
                            <div className="aspect-video w-full">
                                <YouTubeEmbed videoId={heroVideoId} title={article.title} />
                            </div>
                        );
                    }
                    const heroImg = article.featured_image || (article.category === COMMISSIONERS_NOTE_CATEGORY ? COMMISSIONERS_NOTE_COVER : null);
                    return (
                        <div className="relative">
                            {heroImg ? (
                                <LightboxImage
                                    src={heroImg}
                                    alt={article.title}
                                    thumbnailClassName="w-full"
                                    imgClassName="block h-auto w-full"
                                />
                            ) : (
                                <NewsCoverFallback className="aspect-video w-full" />
                            )}
                        </div>
                    );
                })()}

                {/* Content */}
                <div className="p-4 sm:p-8 md:p-12">
                    {/* Category */}
                    <div className="w-fit max-w-full wrap-break-word bg-sffl-red text-white text-xs sm:text-sm font-bold px-4 py-2 mb-4 uppercase">
                        {article.category}
                    </div>

                    {/* Title */}
                    <h1 className="text-2xl sm:text-4xl md:text-5xl font-black text-sffl-navy dark:text-white mb-4 leading-tight wrap-break-word">
                        {article.title}
                    </h1>

                    {/* Meta */}
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm sm:text-base text-gray-600 dark:text-gray-400 mb-6 sm:mb-8 pb-6 border-b dark:border-gray-700">
                        <span className="font-semibold">{article.author}</span>
                        <span aria-hidden="true">•</span>
                        <span>{new Date(article.published_at).toLocaleDateString('en-US', { month: 'long', day: 'numeric', year: 'numeric' })}</span>
                    </div>

                    {/* Article Body */}
                    <RichContent html={article.content} />

                    {/* Comments & Discussions */}
                    <CommentSection entityType="news" entityId={article.id} commentsEnabled={article.comments_enabled} />
                </div>
            </div>

            {/* Related Articles */}
            <div className="bg-gray-50 dark:bg-gray-800 p-4 sm:p-6">
                <h3 className="font-bold text-xl text-sffl-navy dark:text-white mb-4">More News</h3>
                <div className="space-y-3">
                    {relatedNews
                        .filter(a => a.id !== article.id)
                        .slice(0, 3)
                        .map((relatedArticle, idx) => (
                            <Link
                                key={relatedArticle.id}
                                to={`/news/${relatedArticle.slug}`}
                                className="relative block min-h-11 border border-gray-200 dark:border-gray-700 bg-white dark:bg-gray-800 hover:border-sffl-red/50 p-3 transition"
                            >
                                <span
                                    className={`absolute left-0 top-0 bottom-0 w-1 ${idx % 2 === 0 ? 'bg-sffl-red' : 'bg-sffl-navy'}`}
                                    aria-hidden="true"
                                />
                                <div className="font-bold text-sffl-navy dark:text-white hover:text-sffl-red line-clamp-1">
                                    {relatedArticle.title}
                                </div>
                                <div className="text-sm text-gray-500 dark:text-gray-400">{relatedArticle.category}</div>
                            </Link>
                        ))}
                </div>
            </div>
        </div>
    );
};
