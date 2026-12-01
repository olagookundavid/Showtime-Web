import { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import toast from 'react-hot-toast';
import { appSettingsApi } from '../../../services';
import { NEWS_CATEGORIES } from '../../../constants';
import { getApiErrorMessage } from '../../../utils';
import { Button, Field, Select } from '../../ui';
import { SettingsSection } from './SettingsSection';

const APP_SETTINGS_KEY = ['appSettings'] as const;

/**
 * Which category the News section on the homepage opens on. Visitors can still
 * switch it with the dropdown beside "View All News"; this is only where it starts.
 */
export const NewsHomepageSettings = () => {
    const queryClient = useQueryClient();
    const { data } = useQuery({ queryKey: APP_SETTINGS_KEY, queryFn: appSettingsApi.get });

    // undefined until the admin touches the dropdown, so it follows the saved value.
    const [choice, setChoice] = useState<string | undefined>(undefined);
    const [saving, setSaving] = useState(false);

    const saved = data?.news_default_category ?? '';
    const value = choice ?? saved;
    // A saved category that was later removed from the list still shows, so it can be seen and changed.
    const options = saved && !NEWS_CATEGORIES.includes(saved) ? [...NEWS_CATEGORIES, saved] : NEWS_CATEGORIES;

    const save = async () => {
        setSaving(true);
        try {
            const next = await appSettingsApi.setNewsDefaultCategory(value);
            queryClient.setQueryData(APP_SETTINGS_KEY, next);
            setChoice(undefined);
            toast.success(next.news_default_category ? `The homepage now opens on ${next.news_default_category}.` : 'The homepage now opens on all news.');
        } catch (err) {
            toast.error(getApiErrorMessage(err, 'Could not save the homepage category.'));
        } finally {
            setSaving(false);
        }
    };

    return (
        <SettingsSection
            title="Homepage news category"
            description="The News section on the homepage has a category dropdown beside “View All News”. Choose which category it shows when someone first opens the homepage."
            footer={
                <Button onClick={save} loading={saving} disabled={!data || value === saved}>
                    Save homepage category
                </Button>
            }
        >
            <Field label="Opens on" htmlFor="news-homepage-category" hint="“All news” shows the latest articles from every category.">
                <Select
                    id="news-homepage-category"
                    value={value}
                    onChange={(e) => setChoice(e.target.value)}
                    disabled={!data}
                    className="w-full sm:w-64"
                >
                    <option value="">All news</option>
                    {options.map((c) => <option key={c} value={c}>{c}</option>)}
                </Select>
            </Field>
        </SettingsSection>
    );
};
