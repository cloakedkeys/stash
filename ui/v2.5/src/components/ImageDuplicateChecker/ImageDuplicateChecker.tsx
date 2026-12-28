import React, { useState } from "react";
import { Button, Card, Dropdown, Form, Table } from "react-bootstrap";
import { FormattedMessage, useIntl } from "react-intl";
import { Link } from "react-router-dom";
import * as GQL from "src/core/generated-graphql";
import { DeleteImagesDialog } from "../Images/DeleteImagesDialog";
import { LoadingIndicator } from "../Shared/LoadingIndicator";
import { ErrorMessage } from "../Shared/ErrorMessage";
import { Pagination } from "../List/Pagination";
import { objectTitle } from "src/core/files";
import { useCanModify } from "src/hooks/CurrentUser";
import { ImageFileInfo, ImageMergeDialog } from "./ImageMergeDialog";
import {
  DuplicateImage,
  IImageMerge,
  joinSharedGroups,
  tickedImages,
  mergeIntoBest,
  pickKept,
} from "./imageMerge";

const pageSize = 20;

const ImageDuplicateChecker: React.FC = () => {
  const intl = useIntl();
  // viewers can look for duplicates, but not delete or merge them
  const canModify = useCanModify();
  const [distance, setDistance] = useState(0);
  const [page, setPage] = useState(1);
  const [selected, setSelected] = useState<GQL.SlimImageDataFragment[]>();
  const [merges, setMerges] = useState<IImageMerge[]>();
  const [checked, setChecked] = useState<Set<string>>(new Set());
  const { data, loading, error, refetch } = GQL.useFindDuplicateImagesQuery({
    fetchPolicy: "no-cache",
    variables: { distance },
  });
  if (loading) return <LoadingIndicator />;
  if (error) return <ErrorMessage error={error.message} />;
  const groups = data?.findDuplicateImages ?? [];
  const currentPage = Math.min(
    page,
    Math.max(1, Math.ceil(groups.length / pageSize))
  );

  const pageGroups = groups.slice(
    (currentPage - 1) * pageSize,
    currentPage * pageSize
  );
  const checkedImages = tickedImages(pageGroups, checked);

  function toggle(id: string) {
    const ret = new Set(checked);
    if (!ret.delete(id)) ret.add(id);
    setChecked(ret);
  }

  function selectAllBut(pick: (group: DuplicateImage[]) => DuplicateImage) {
    setChecked(
      new Set(
        joinSharedGroups(pageGroups).flatMap((group) => {
          const keep = pick(group);
          return group.filter((i) => i.id !== keep.id).map((i) => i.id);
        })
      )
    );
  }

  // only the ticked images of the group, if there are any
  function mergeInto(keep: DuplicateImage, group: DuplicateImage[]) {
    const others = group.filter((i) => i !== keep);
    const ticked = others.filter((i) => checked.has(i.id));
    setMerges([{ keep, others: ticked.length > 0 ? ticked : others }]);
  }

  function onChanged() {
    setChecked(new Set());
    void refetch();
  }

  return (
    <Card className="col col-xl-12 mx-auto p-3">
      <h4>
        <FormattedMessage id="config.tools.image_duplicate_checker" />
      </h4>
      <p>
        <FormattedMessage id="image_dupe_check.description" />
      </p>
      <Form.Group controlId="image-duplicate-distance">
        <Form.Label>
          <FormattedMessage id="dupe_check.search_accuracy_label" />
        </Form.Label>
        <Form.Control
          as="select"
          value={distance}
          onChange={(event) => {
            setDistance(Number(event.currentTarget.value));
            setPage(1);
            setChecked(new Set());
          }}
        >
          {[
            ["exact", 0],
            ["high", 4],
            ["medium", 8],
            ["low", 10],
          ].map(([label, value]) => (
            <option key={value} value={value}>
              {intl.formatMessage({ id: "dupe_check.options." + label })}
            </option>
          ))}
        </Form.Control>
      </Form.Group>
      <p>
        <FormattedMessage
          id="dupe_check.found_sets"
          values={{ setCount: groups.length }}
        />
      </p>
      {selected && (
        <DeleteImagesDialog
          selected={selected}
          onClose={(deleted) => {
            setSelected(undefined);
            if (deleted) onChanged();
          }}
        />
      )}
      {merges && (
        <ImageMergeDialog
          merges={merges}
          onClose={(merged) => {
            setMerges(undefined);
            if (merged) onChanged();
          }}
        />
      )}
      {canModify && groups.length > 0 && (
        <div className="d-flex flex-wrap mb-2" style={{ gap: "0.5rem" }}>
          <Dropdown>
            <Dropdown.Toggle variant="secondary" id="image-select-options">
              <FormattedMessage id="dupe_check.select_options" />
            </Dropdown.Toggle>
            <Dropdown.Menu className="bg-secondary text-white">
              <Dropdown.Item onClick={() => setChecked(new Set())}>
                <FormattedMessage id="dupe_check.select_none" />
              </Dropdown.Item>
              {(
                [
                  [
                    "dupe_check.select_all_but_largest_resolution",
                    pickKept.resolution,
                  ],
                  ["dupe_check.select_all_but_largest_file", pickKept.file],
                  ["image_dupe_check.select_all_but_oldest", pickKept.oldest],
                  [
                    "image_dupe_check.select_all_but_youngest",
                    pickKept.youngest,
                  ],
                ] as const
              ).map(([id, pick]) => (
                <Dropdown.Item key={id} onClick={() => selectAllBut(pick)}>
                  <FormattedMessage id={id} />
                </Dropdown.Item>
              ))}
            </Dropdown.Menu>
          </Dropdown>
          <Button
            variant="secondary"
            onClick={() => setMerges(mergeIntoBest(pageGroups))}
          >
            <FormattedMessage id="image_dupe_check.merge_page" />
          </Button>
          {checkedImages.length > 0 && (
            <Button variant="danger" onClick={() => setSelected(checkedImages)}>
              <FormattedMessage
                id="image_dupe_check.delete_selected"
                values={{ count: checkedImages.length }}
              />
            </Button>
          )}
        </div>
      )}
      {pageGroups.map((group) => (
        <Table
          responsive
          striped
          key={group.map((image) => image.id).join("-")}
        >
          <thead>
            <tr>
              <th> </th>
              <th>{intl.formatMessage({ id: "image" })}</th>
              <th>{intl.formatMessage({ id: "files" })}</th>
              <th>
                {canModify && intl.formatMessage({ id: "actions.delete" })}
              </th>
            </tr>
          </thead>
          <tbody>
            {group.map((image) => (
              <tr
                key={image.id}
                onClick={(e) => {
                  if (!canModify) return;
                  // controls keep their own actions
                  if ((e.target as Element).closest("a, button, input")) {
                    return;
                  }
                  toggle(image.id);
                }}
              >
                <td>
                  {canModify && (
                    <Form.Check
                      checked={checked.has(image.id)}
                      onChange={() => toggle(image.id)}
                    />
                  )}
                </td>
                <td>
                  <Link to={"/images/" + image.id}>
                    <img src={image.paths.thumbnail ?? ""} alt="" width={100} />
                    <span className="ml-2">
                      {objectTitle({
                        title: image.title,
                        files: image.visual_files,
                      })}
                    </span>
                  </Link>
                </td>
                <td className="text-break">
                  {image.visual_files.map((file) => (
                    <div key={file.id}>{file.path}</div>
                  ))}
                  <ImageFileInfo image={image} />
                </td>
                <td>
                  {canModify && (
                    <>
                      <Button
                        variant="danger"
                        onClick={() => setSelected([image])}
                      >
                        <FormattedMessage id="actions.delete" />
                      </Button>
                      <Button
                        className="ml-2"
                        data-action="merge"
                        onClick={() => mergeInto(image, group)}
                      >
                        <FormattedMessage id="image_dupe_check.merge_into_this" />
                      </Button>
                    </>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </Table>
      ))}
      <Pagination
        itemsPerPage={pageSize}
        currentPage={currentPage}
        totalItems={groups.length}
        metadataByline={[]}
        onChangePage={(p) => {
          setPage(p);
          setChecked(new Set());
        }}
      />
    </Card>
  );
};

export default ImageDuplicateChecker;
