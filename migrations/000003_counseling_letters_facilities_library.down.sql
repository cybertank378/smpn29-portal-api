-- 000003_counseling_letters_facilities_library.down.sql

DROP TABLE IF EXISTS library_loans;
DROP TABLE IF EXISTS library_books;
DROP TABLE IF EXISTS room_bookings;
DROP TABLE IF EXISTS facility_tickets;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS approval_requests;
DROP TABLE IF EXISTS letters;
DROP SEQUENCE IF EXISTS letters_number_seq;
DROP TABLE IF EXISTS counseling_logs;
