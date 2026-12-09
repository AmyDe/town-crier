import { render, screen } from '@testing-library/react';
import { describe, it, expect } from 'vitest';
import { Faq } from '../Faq';

describe('Faq', () => {
  it('renders a section with id="faq"', () => {
    const { container } = render(<Faq />);

    const section = container.querySelector('section#faq');
    expect(section).toBeInTheDocument();
  });

  it('renders a section heading', () => {
    render(<Faq />);

    expect(
      screen.getByRole('heading', { name: /frequently asked questions/i }),
    ).toBeInTheDocument();
  });

  it('renders six details/summary elements', () => {
    const { container } = render(<Faq />);

    const details = container.querySelectorAll('details');
    expect(details).toHaveLength(6);
  });

  it('renders question about data source', () => {
    render(<Faq />);

    expect(screen.getByText(/where does the data come from/i)).toBeInTheDocument();
  });

  it('renders question about coverage', () => {
    render(<Faq />);

    expect(screen.getByText(/which areas do you cover/i)).toBeInTheDocument();
  });

  it('coverage answer names the whole UK including Northern Ireland', () => {
    render(<Faq />);

    const coverageAnswer = screen
      .getByText(/which areas do you cover/i)
      .closest('details')!
      .querySelector('p')!;
    expect(coverageAnswer.textContent).toMatch(/Northern Ireland/i);
    expect(coverageAnswer.textContent).not.toMatch(/\b417\b/);
  });

  it('renders question about free tier', () => {
    render(<Faq />);

    expect(screen.getByText(/is there a free tier/i)).toBeInTheDocument();
  });

  it('answers the leads question directly after the free tier question', () => {
    const { container } = render(<Faq />);

    const details = Array.from(container.querySelectorAll('details'));
    const freeTier = details.findIndex(
      (detail) => detail.querySelector('summary')?.textContent === 'Is there a free tier?',
    );
    const leads = details[freeTier + 1];

    expect(leads?.querySelector('summary')?.textContent).toBe(
      'Can I use Town Crier to find leads?',
    );
    expect(leads?.querySelector('p')?.textContent).toBe(
      'Yes. Pro has trade filters. Pick your trade, such as extensions, roofing or solar panels, and you only get alerts for applications in your zones that could be a lead. Pick nothing and you get everything. Alerts can also go to Slack, Discord or your own system by webhook.',
    );
  });

  it('renders question about community use', () => {
    render(<Faq />);

    expect(screen.getByText(/can communities use town crier/i)).toBeInTheDocument();
  });

  it('renders question about notification speed', () => {
    render(<Faq />);

    expect(screen.getByText(/how quickly will i be notified/i)).toBeInTheDocument();
  });

  it('renders answer text for each question', () => {
    const { container } = render(<Faq />);

    const details = container.querySelectorAll('details');
    details.forEach((detail) => {
      const summary = detail.querySelector('summary');
      expect(summary).toBeInTheDocument();

      const answerText = detail.textContent!.replace(summary!.textContent!, '').trim();
      expect(answerText.length).toBeGreaterThan(0);
    });
  });

  it('describes Free tier digest as weekly (not daily)', () => {
    render(<Faq />);

    // The free tier FAQ answer must say weekly, not daily
    const freeAnswer = screen.getByText(/is there a free tier/i)
      .closest('details')!
      .querySelector('p')!;
    expect(freeAnswer.textContent).toMatch(/weekly/i);
    expect(freeAnswer.textContent).not.toMatch(/daily/i);
  });
});
