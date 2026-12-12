'use strict';

// Fixed teaching example. No game session, storage, or network calls.
const stops = [
  {
    title: 'What should you do before buying?',
    text: 'You’re at a protected port. It sells ore for 12 credits, but you haven’t found a buyer. Save this price for later.',
    choices: ['Travel · Scan sector', 'Trade · Buy 30 ore'],
    correct: 0,
    hint: 'A full hold leaves no room for the route planner to suggest a purchase. Keep it empty and record this port’s prices first.',
  },
  {
    title: 'Scan complete. Where is the buyer?',
    text: 'All three goods here say SELL. There’s a warp to sector 23. Explore with empty holds to see what the next port wants.',
    choices: ['Intel · Trade routes', 'Travel · Move to #23'],
    correct: 1,
    hint: 'You’ve only recorded a supplier. You need a second port with demand before you can plan a sale.',
  },
  {
    title: 'You found a port that says BUY.',
    text: 'Sector 23 pays 18 per ore. You have none aboard. How do you save this offer for the route planner?',
    choices: ['Trade · Sell 3 ore', 'Travel · Scan sector'],
    correct: 1,
    hint: 'You can sell only what you carry. A scan records this buyer so you can plan a delivery.',
  },
  {
    title: 'Both prices are on file.',
    text: 'The buyer pays 6 credits more per unit. Which control checks the path, available turns and cargo space?',
    choices: ['Intel · Trade routes', 'My map · My sector'],
    correct: 0,
    hint: 'My sector centers the map on your ship. Use the comparison in Intel to see a buying and selling path.',
  },
  {
    title: 'Path [23 7 23] · Where do you go first?',
    text: 'You’re already at #23. Buy at #7 for 12 each, then sell at #23 for 18. The route needs four turns, including both trades.',
    choices: ['Trade · Buy at #23', 'Travel · Move to #7'],
    correct: 1,
    hint: 'BUY at the port in #23 means it wants your ore. Fly to the supplier first.',
  },
  {
    title: 'Load three ore at sector 7.',
    text: 'The port says SELL. Check which order puts three ore in your hold for 36 credits.',
    choices: ['Buy from port · −36', 'Sell to port · +36'],
    correct: 0,
    hint: 'The port is the seller. You’re the buyer, so your balance should fall.',
  },
  {
    title: 'Three ore aboard. Where can you sell?',
    text: 'You have 964 credits left. Deliver this load to the buyer on your saved route.',
    choices: ['Sell at #7', 'Travel · Move to #23'],
    correct: 1,
    hint: 'The supplier won’t buy its own ore back. Follow the last leg of the path to #23.',
  },
  {
    title: 'The buyer still wants all three.',
    text: 'The quote is 18 per unit. Choose the order that empties your hold and pays you 54 credits.',
    choices: ['Sell to port · +54', 'Buy from port · −54'],
    correct: 0,
    hint: 'You’re delivering cargo to a BUY port. Choose Sell to port and look for a positive credit change.',
  },
];

const byId = id => document.getElementById(id);
const choices = byId('choices');
const hint = byId('hint');
const promptTitle = byId('prompt');
let step = 0;

function renderLesson(advance = false) {
  const current = stops[step];
  const atBuyer = (step >= 2 && step <= 4) || step >= 7;
  // Checking routes is free. Every other successful choice uses one turn.
  byId('lessonStep').textContent = current ? 'Practice · ' + (step + 1) + ' of ' + stops.length : 'Practice complete';
  byId('port7').classList.toggle('here', !atBuyer);
  byId('port23').classList.toggle('here', atBuyer);
  byId('quote23').textContent = step < 2 ? 'Unexplored' : 'BUY · Ore 18';
  byId('simCredits').textContent = !current ? '1,018' : step >= 6 ? '964' : '1,000';
  byId('simOre').textContent = step >= 6 && current ? '3 / 30' : '0 / 30';
  byId('simTurns').textContent = String(100 - step + (step >= 4 ? 1 : 0));
  promptTitle.textContent = current?.title ?? 'You made 18 credits in seven turns.';
  byId('proposal').textContent = current?.text ??
    'You spent 36 and earned 54. Scouting took three turns and delivery took four. Before repeating the trip, check that the buyer still wants ore at a good price.';
  hint.textContent = '';
  choices.replaceChildren();
  byId('graduated').hidden = Boolean(current);
  current?.choices.forEach((label, index) => {
    const button = document.createElement('button');
    button.type = 'button';
    button.textContent = label;
    button.addEventListener('click', () => {
      if (index !== current.correct) {
        hint.textContent = current.hint;
        return;
      }
      step++;
      renderLesson(true);
    });
    choices.append(button);
  });
  if (advance) promptTitle.focus({ preventScroll: true });
}

byId('restart').addEventListener('click', () => {
  step = 0;
  renderLesson(true);
});
renderLesson();
byId('lesson').hidden = false;
