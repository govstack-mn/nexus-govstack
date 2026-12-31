-- +goose Up

-- Records that are there already are found in the other alphabet too, as
-- find.Indexed writes them from now on. The folding is backend/pkg/find's.
UPDATE records SET words = words || to_tsvector('simple', replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(replace(translate(lower(array_to_string(tsvector_to_array(words), ' ')), 'абвгдезийклмноөпрстуүфыьъэқңғұіһәöüoqwАБВГДЕЗИЙКЛМНОӨПРСТУҮФЫЬЪЭҚҢҒҰІҺӘÖÜOQWЁЮЯЖХЦЧШЩ', 'abvgdeziiklmnuuprstuufiiieknguihauuukvabvgdeziiklmnuuprstuufiiieknguihauuukvёюяжхцчшщ'), 'ё', 'yu'), 'ю', 'yu'), 'я', 'ya'), 'ж', 'j'), 'х', 'kh'), 'ц', 'ts'), 'ч', 'ch'), 'ш', 'sh'), 'щ', 'sh'), 'ye', 'e'), 'y', 'i'), 'zh', 'j'), 'sh', E'\x01'), 'ch', E'\x02'), 'kh', 'h'), 'x', 'h'), 'h', 'kh'), 'c', 'ts'), E'\x01', 'sh'), E'\x02', 'ch'), '-', ''), '.', ' '), 'aa', 'a'), 'bb', 'b'), 'cc', 'c'), 'dd', 'd'), 'ee', 'e'), 'ff', 'f'), 'gg', 'g'), 'hh', 'h'), 'ii', 'i'), 'jj', 'j'), 'kk', 'k'), 'll', 'l'), 'mm', 'm'), 'nn', 'n'), 'oo', 'o'), 'pp', 'p'), 'qq', 'q'), 'rr', 'r'), 'ss', 's'), 'tt', 't'), 'uu', 'u'), 'vv', 'v'), 'ww', 'w'), 'xx', 'x'), 'yy', 'y'), 'zz', 'z'));

-- +goose Down
-- The release before reads these words as well.
SELECT 1;
