/* Demo data shared by every prototype screen.
   Answer keys are verified facts. Per-question stats (d = % choosing each option, t = avg seconds) are SIMULATED.
   Source tags are generic on purpose: real "previous year" tags must come from real papers. */
window.DATA = (() => {
  const Q = [
    { id: 101, s: "GK", tp: "Bangladesh Affairs", lang: "bn", diff: 1, src: "Prev. year · BCS Prelim",
      q: "বাংলাদেশের জাতীয় ফুল কোনটি?", o: ["শাপলা", "গোলাপ", "শিমুল", "পদ্ম"], a: 0, d: [91, 2, 3, 4], t: 9,
      x: "শাপলা (সাদা শাপলা) বাংলাদেশের জাতীয় ফুল। এটি জাতীয় প্রতীকেও আছে।" },
    { id: 102, s: "Math", tp: "Profit & Loss", lang: "en", diff: 2, src: "Prev. year · Bank (Officer)",
      q: "A shopkeeper buys an item for ৳800 and sells it for ৳920. What is the profit percentage?", o: ["12%", "15%", "18%", "20%"], a: 1, d: [14, 68, 11, 7], t: 41,
      x: "Profit = 920 − 800 = ৳120. Profit % = 120 ÷ 800 × 100 = 15%. Always divide by the cost price, not the selling price." },
    { id: 103, s: "Math", tp: "Percentage", lang: "en", diff: 1, src: "Model test",
      q: "If 15% of a number is 45, what is the number?", o: ["250", "300", "350", "675"], a: 1, d: [6, 81, 5, 8], t: 28,
      x: "0.15 × n = 45 → n = 45 ÷ 0.15 = 300." },
    { id: 104, s: "Science", tp: "General Science", lang: "en", diff: 1, src: "Prev. year · Primary Asst. Teacher",
      q: "Which gas do plants absorb from the air during photosynthesis?", o: ["Oxygen", "Nitrogen", "Carbon dioxide", "Hydrogen"], a: 2, d: [17, 4, 77, 2], t: 12,
      x: "Plants take in carbon dioxide (CO₂) and, using sunlight and water, produce glucose and release oxygen." },
    { id: 105, s: "English", tp: "Vocabulary", lang: "en", diff: 2, src: "Prev. year · BCS Prelim",
      q: "Choose the word closest in meaning to “Candid”.", o: ["Frank", "Secretive", "Cautious", "Rude"], a: 0, d: [62, 9, 12, 17], t: 18,
      x: "Candid = open, honest, frank. “Rude” is a common trap: candid speech can feel blunt, but the word itself means honest." },
    { id: 106, s: "Bangla", tp: "Bangla Literature", lang: "bn", diff: 1, src: "Prev. year · BCS Prelim",
      q: "‘গীতাঞ্জলি’ কাব্যগ্রন্থের রচয়িতা কে?", o: ["কাজী নজরুল ইসলাম", "রবীন্দ্রনাথ ঠাকুর", "মাইকেল মধুসূদন দত্ত", "জীবনানন্দ দাশ"], a: 1, d: [5, 89, 4, 2], t: 10,
      x: "‘গীতাঞ্জলি’ রবীন্দ্রনাথ ঠাকুরের রচনা। এর ইংরেজি অনুবাদের (Song Offerings) জন্য তিনি ১৯১৩ সালে নোবেল পুরস্কার পান।" },
    { id: 107, s: "ICT", tp: "ICT Basics", lang: "en", diff: 1, src: "Model test",
      q: "1 byte is equal to how many bits?", o: ["4", "8", "16", "32"], a: 1, d: [4, 90, 4, 2], t: 7,
      x: "1 byte = 8 bits. 4 bits is called a nibble." },
    { id: 108, s: "GK", tp: "International Affairs", lang: "en", diff: 2, src: "Prev. year · Bank (Officer)",
      q: "What is the capital of Australia?", o: ["Sydney", "Melbourne", "Canberra", "Perth"], a: 2, d: [38, 9, 50, 3], t: 11,
      x: "Canberra is the capital. Sydney is the largest city, which is why it's the most-chosen wrong answer." },
    { id: 109, s: "GK", tp: "Bangladesh Affairs", lang: "bn", diff: 1, src: "Prev. year · NTRCA",
      q: "বাংলাদেশের স্বাধীনতা দিবস কোন তারিখে পালিত হয়?", o: ["১৬ ডিসেম্বর", "২১ ফেব্রুয়ারি", "২৬ মার্চ", "১৪ এপ্রিল"], a: 2, d: [21, 2, 76, 1], t: 9,
      x: "২৬ মার্চ স্বাধীনতা দিবস। ১৬ ডিসেম্বর হলো বিজয় দিবস: এ দুটি গুলিয়ে ফেলা সবচেয়ে সাধারণ ভুল।" },
    { id: 110, s: "Math", tp: "Averages", lang: "en", diff: 1, src: "Model test",
      q: "What is the average of 12, 15 and 18?", o: ["14", "15", "16", "45"], a: 1, d: [3, 92, 2, 3], t: 13,
      x: "(12 + 15 + 18) ÷ 3 = 45 ÷ 3 = 15. 45 is the sum: a classic careless-mistake option." },
    { id: 111, s: "Math", tp: "Interest", lang: "en", diff: 2, src: "Prev. year · Bank (Officer)",
      q: "What is the simple interest on ৳5,000 at 10% per annum for 2 years?", o: ["৳500", "৳1,000", "৳1,050", "৳1,100"], a: 1, d: [8, 64, 24, 4], t: 36,
      x: "SI = P × R × T ÷ 100 = 5000 × 10 × 2 ÷ 100 = ৳1,000. ৳1,050 would be compound interest." },
    { id: 112, s: "English", tp: "Vocabulary", lang: "en", diff: 2, src: "Model test",
      q: "Choose the antonym of “Scarce”.", o: ["Rare", "Abundant", "Meagre", "Sparse"], a: 1, d: [12, 71, 8, 9], t: 14,
      x: "Scarce = in short supply. Its opposite is abundant. Rare, meagre and sparse are all near-synonyms." },
    { id: 113, s: "ICT", tp: "Number Systems", lang: "en", diff: 2, src: "Prev. year · BCS Prelim",
      q: "What is the binary representation of decimal 10?", o: ["1010", "1100", "1001", "0110"], a: 0, d: [66, 15, 12, 7], t: 31,
      x: "10 = 8 + 2 = 1·2³ + 0·2² + 1·2¹ + 0·2⁰ → 1010." },
    { id: 114, s: "GK", tp: "Geography", lang: "en", diff: 1, src: "Model test",
      q: "Which is the largest ocean in the world?", o: ["Atlantic", "Indian", "Arctic", "Pacific"], a: 3, d: [11, 6, 2, 81], t: 8,
      x: "The Pacific Ocean is the largest and deepest ocean." },
    { id: 115, s: "Math", tp: "Arithmetic", lang: "en", diff: 1, src: "Model test",
      q: "√144 + √81 = ?", o: ["19", "21", "23", "225"], a: 1, d: [5, 84, 6, 5], t: 15,
      x: "√144 = 12 and √81 = 9, so the sum is 21. (√(144+81) = 15 is a different thing.)" },
    { id: 116, s: "Bangla", tp: "Bangla Literature", lang: "bn", diff: 1, src: "Prev. year · Primary Asst. Teacher",
      q: "বাংলাদেশের জাতীয় কবি কে?", o: ["রবীন্দ্রনাথ ঠাকুর", "কাজী নজরুল ইসলাম", "জসীমউদ্‌দীন", "শামসুর রাহমান"], a: 1, d: [9, 86, 3, 2], t: 8,
      x: "কাজী নজরুল ইসলাম বাংলাদেশের জাতীয় কবি। রবীন্দ্রনাথ ঠাকুর জাতীয় সংগীত ‘আমার সোনার বাংলা’-র রচয়িতা।" },
    { id: 117, s: "ICT", tp: "ICT Basics", lang: "en", diff: 1, src: "Model test",
      q: "HTML stands for:", o: ["HyperText Markup Language", "High Transfer Machine Language", "HyperText Making Links", "Home Tool Markup Language"], a: 0, d: [88, 3, 4, 5], t: 9,
      x: "HTML = HyperText Markup Language, the standard language for web page structure." },
    { id: 118, s: "Science", tp: "General Science", lang: "en", diff: 2, src: "Prev. year · BCS Prelim",
      q: "What is the chemical symbol of sodium?", o: ["So", "Sd", "Na", "S"], a: 2, d: [24, 5, 67, 4], t: 10,
      x: "Na, from the Latin “natrium”. S is sulphur." },
    { id: 119, s: "Science", tp: "General Science", lang: "en", diff: 1, src: "Model test",
      q: "Which planet is known as the Red Planet?", o: ["Venus", "Mars", "Jupiter", "Mercury"], a: 1, d: [6, 89, 3, 2], t: 6,
      x: "Mars looks red because of iron oxide (rust) on its surface." },
    { id: 120, s: "English", tp: "Grammar", lang: "en", diff: 1, src: "Prev. year · NTRCA",
      q: "She ___ to school every day.", o: ["go", "goes", "going", "gone"], a: 1, d: [7, 87, 4, 2], t: 9,
      x: "Simple present with a third-person singular subject (she) takes -s/-es: “goes”." },
  ];

  const LETTERS = { en: ["A", "B", "C", "D", "E"], bn: ["ক", "খ", "গ", "ঘ", "ঙ"] };

  const EXAM = {
    id: "mini-mock-07",
    title: "BCS Preliminary · Mini Mock #07",
    durationMin: 20,
    pos: 1, neg: 0.5, cutoff: 11.5,
    participants: 1284, avg: 10.9, topper: 19.5,
  };

  const SUBJECTS = [
    { k: "Bangla", c: "var(--omr)" }, { k: "English", c: "var(--blue)" }, { k: "Math", c: "var(--green)" },
    { k: "GK", c: "#b9770e" }, { k: "Science", c: "#7b4bc4" }, { k: "ICT", c: "#0e8a95" },
  ];

  // mastery 0..1 per topic (simulated) with real-exam weight
  const TOPICS = [
    ["Bangla", "Bangla Literature", .82, 3], ["Bangla", "Grammar (ব্যাকরণ)", .48, 3], ["Bangla", "Synonyms & Antonyms", .66, 2],
    ["English", "Vocabulary", .58, 3], ["English", "Grammar", .71, 3], ["English", "Literature", .34, 2],
    ["Math", "Percentage", .77, 2], ["Math", "Profit & Loss", .41, 2], ["Math", "Interest", .52, 2], ["Math", "Averages", .88, 1], ["Math", "Geometry", .29, 2], ["Math", "Algebra", .45, 2],
    ["GK", "Bangladesh Affairs", .73, 4], ["GK", "International Affairs", .39, 4], ["GK", "Geography", .61, 2],
    ["Science", "General Science", .69, 3], ["Science", "Physics basics", .37, 1],
    ["ICT", "ICT Basics", .9, 2], ["ICT", "Number Systems", .55, 1], ["ICT", "Networking", .26, 1],
  ].map(([s, name, m, w]) => ({ s, name, m, w }));

  const USER = { name: "Rafi", initials: "RF", target: "46th BCS (target)", examDate: "2027-05-14", streak: 12, dailyGoal: 100, todayDone: 64 };

  return { Q, LETTERS, EXAM, SUBJECTS, TOPICS, USER };
})();
