-- +goose Up
-- CSE subject for the ICT & tech job exams (content/topics.csv). Its topics
-- are created by imports, like every other subject's.
INSERT INTO subjects (name, name_bn, sort_order)
SELECT 'CSE', 'কম্পিউটার বিজ্ঞান ও প্রকৌশল', 7
WHERE NOT EXISTS (SELECT 1 FROM subjects WHERE lower(name) = 'cse');

-- +goose Down
DELETE FROM subjects WHERE name = 'CSE' AND NOT EXISTS (SELECT 1 FROM topics t JOIN subjects s ON s.id = t.subject_id WHERE s.name = 'CSE');
