import {render, screen} from '@testing-library/react';
import {describe, expect, it} from 'vitest';
import type {SongStatus} from '../../api/types';
import {StatusBadge} from './StatusBadge';

describe('StatusBadge', () => {
  it('shows the label for a known status', () => {
    render(<StatusBadge status="nailed" />);
    expect(screen.getByText('Nailed!')).toBeInTheDocument();
  });

  it('shows the raw status when it is unknown', () => {
    render(<StatusBadge status={'mastered' as SongStatus} />);
    expect(screen.getByText('mastered')).toBeInTheDocument();
  });
});
