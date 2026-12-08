import { StarIcon } from '@heroicons/react/24/outline';
import { StarIcon as StarSolidIcon } from '@heroicons/react/24/solid';
import { Button } from '../../components';

interface Props {
    on: boolean;
    multiplier: number;
    onToggle: (on: boolean) => void;
}

/** "Banker" doubles the points on one pick. Only offered on a pick that has been made. */
export const BankerToggle = ({ on, multiplier, onToggle }: Props) => (
    <Button
        size="sm"
        variant={on ? 'gold' : 'secondary'}
        icon={on ? StarSolidIcon : StarIcon}
        aria-pressed={on}
        onClick={() => onToggle(!on)}
    >
        {on ? `Banker x${multiplier}` : 'Make it my Banker'}
    </Button>
);
